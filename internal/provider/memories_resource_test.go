package provider_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/usespotlightai/terraform-provider-spotlight/internal/acctest"
	"github.com/usespotlightai/terraform-provider-spotlight/internal/fakeapi"
)

const (
	memoriesAddress       = "spotlight_memories.core"
	stationMemoriesAddr   = "spotlight_memories.implementation"
	uploadRetries         = "---\nrepository: acme/api\npaths:\n  - src/uploads\n---\nUploads retry in the request, not from a queue.\n"
	reviewWaits           = "Code review waits for the pull request checks.\n"
	memoriesSourceFolder  = "memory/core"
	memoriesSourceProject = "acme/platform"
)

func memoriesConfig(files map[string]string) string {
	var entries strings.Builder
	for name, content := range files {
		fmt.Fprintf(&entries, "    %q = %q\n", name, content)
	}

	return acctest.Workspace + fmt.Sprintf(`
resource "spotlight_memories" "core" {
  team_id = spotlight_team.core.id
  source = {
    repository = %q
    path       = %q
  }
  files = {
%s  }
}
`, memoriesSourceProject, memoriesSourceFolder, entries.String())
}

func stationMemoriesConfig(station string) string {
	return acctest.Workspace + fmt.Sprintf(`
resource "spotlight_memories" "implementation" {
  team_id = spotlight_team.core.id
  line    = "delivery"
  station = %q
  files = {
    upload-retries = %q
  }
}
`, station, uploadRetries)
}

func memoriesImportID(address string) resource.ImportStateIdFunc {
	return func(state *terraform.State) (string, error) {
		workspace := state.RootModule().Resources["spotlight_workspace.acme"].Primary.ID

		return acctest.ImportID(workspace, address), nil
	}
}

func checkedMemorySets(fake *fakeapi.Server) int {
	checked := 0
	for _, each := range fake.Requests() {
		if strings.HasSuffix(each.Path, "/memory-sets/check") {
			checked++
		}
	}

	return checked
}

func TestMemoriesLifecycle(t *testing.T) {
	fake := fakeapi.New(t)
	fake.Folder(memoriesSourceProject, memoriesSourceFolder, map[string]string{"upload-retries": uploadRetries})

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		CheckDestroy:             acctest.NoneLeft(fake, "memory-set", "team", "workspace"),
		Steps: []resource.TestStep{
			{
				Config: memoriesConfig(map[string]string{"upload-retries": uploadRetries}),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(memoriesAddress, "address", "core"),
					resource.TestCheckNoResourceAttr(memoriesAddress, "line"),
					resource.TestCheckResourceAttr(memoriesAddress, "files.%", "1"),
					resource.TestCheckResourceAttr(memoriesAddress, "source.repository", memoriesSourceProject),
					resource.TestCheckResourceAttr(memoriesAddress, "writable", "true"),
					resource.TestCheckResourceAttr(memoriesAddress, "warnings.#", "0"),
				),
			},
			{
				ResourceName:      memoriesAddress,
				ImportState:       true,
				ImportStateIdFunc: memoriesImportID("core"),
				ImportStateVerify: true,
			},
			{
				Config: memoriesConfig(map[string]string{"upload-retries": uploadRetries, "review-waits": reviewWaits}),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(memoriesAddress, plancheck.ResourceActionUpdate),
						plancheck.ExpectUnknownValue(memoriesAddress, tfjsonpath.New("writable")),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(memoriesAddress, "files.%", "2"),
					resource.TestCheckResourceAttr(memoriesAddress, "writable", "false"),
					resource.TestCheckResourceAttr(memoriesAddress, "warnings.#", "1"),
					resource.TestCheckResourceAttr(memoriesAddress, "warnings.0.path", "source"),
					resource.TestMatchResourceAttr(memoriesAddress, "warnings.0.message", regexp.MustCompile(`files do not match acme/platform/memory/core`)),
					func(*terraform.State) error {
						if checkedMemorySets(fake) == 0 {
							return fmt.Errorf("the plan did not check the memory set")
						}

						return nil
					},
				),
			},
			{
				PreConfig: func() {
					fake.Change(fake.IDOf("memory-set", "core"), func(fields map[string]any) {
						fields["files"] = map[string]any{"upload-retries": "Changed outside Terraform.\n"}
					})
				},
				Config: memoriesConfig(map[string]string{"upload-retries": uploadRetries, "review-waits": reviewWaits}),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(memoriesAddress, plancheck.ResourceActionUpdate)},
				},
				Check: resource.TestCheckResourceAttr(memoriesAddress, "files.%", "2"),
			},
		},
	})
}

func TestMemoriesOfAStation(t *testing.T) {
	fake := fakeapi.New(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		CheckDestroy:             acctest.NoneLeft(fake, "memory-set", "team", "workspace"),
		Steps: []resource.TestStep{
			{
				Config: stationMemoriesConfig("implementation"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(stationMemoriesAddr, "address", "core/delivery/implementation"),
					resource.TestCheckResourceAttr(stationMemoriesAddr, "line", "delivery"),
					resource.TestCheckResourceAttr(stationMemoriesAddr, "station", "implementation"),
					resource.TestCheckNoResourceAttr(stationMemoriesAddr, "source"),
					resource.TestCheckResourceAttr(stationMemoriesAddr, "writable", "false"),
				),
			},
			{
				ResourceName:      stationMemoriesAddr,
				ImportState:       true,
				ImportStateIdFunc: memoriesImportID("core/delivery/implementation"),
				ImportStateVerify: true,
			},
			{
				Config: stationMemoriesConfig("code-review"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(stationMemoriesAddr, plancheck.ResourceActionReplace)},
				},
				Check: resource.TestCheckResourceAttr(stationMemoriesAddr, "address", "core/delivery/code-review"),
			},
		},
	})
}

func TestMemoriesImportsByIdentity(t *testing.T) {
	fake := fakeapi.New(t)

	resource.UnitTest(t, resource.TestCase{
		TerraformVersionChecks:   acctest.Identity,
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config:            stationMemoriesConfig("implementation"),
				ConfigStateChecks: acctest.ExpectIdentity(stationMemoriesAddr),
			},
			acctest.ImportedByIdentity(stationMemoriesAddr),
		},
	})
}

func TestMemoriesPlanRefusesWhatTheApplyWould(t *testing.T) {
	fake := fakeapi.New(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{Config: acctest.Workspace},
			{
				Config:      memoriesConfig(map[string]string{"Upload.md": uploadRetries}),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)Invalid memory set at files\["Upload\.md"\].*lowercase letters, digits`),
			},
			{
				Config:      memoriesConfig(map[string]string{"upload-retries": "---\nkind: rule\n---\nUploads retry.\n"}),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)Invalid memory set at files\["upload-retries"\].*has only repository and paths in its\s+frontmatter,\s+not kind`),
			},
			{
				Config: memoriesConfig(map[string]string{"upload-retries": uploadRetries}),
				Check: func(*terraform.State) error {
					if checkedMemorySets(fake) < 3 {
						return fmt.Errorf("the plans checked the memory set %d times", checkedMemorySets(fake))
					}

					return nil
				},
			},
		},
	})
}

func TestMemoriesStationNeedsALine(t *testing.T) {
	fake := fakeapi.New(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config: acctest.Workspace + `
resource "spotlight_memories" "core" {
  team_id = spotlight_team.core.id
  station = "implementation"
  files   = {}
}
`,
				ExpectError: regexp.MustCompile(`(?s)Attribute "line" must be specified when "station" is specified`),
			},
		},
	})
}
