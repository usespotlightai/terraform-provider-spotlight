package provider_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/usespotlightai/terraform-provider-spotlight/internal/acctest"
	"github.com/usespotlightai/terraform-provider-spotlight/internal/client"
	"github.com/usespotlightai/terraform-provider-spotlight/internal/fakeapi"
)

const teamJudgeAddress = "spotlight_team_judge.core"

const teamJudgeProfiles = `
resource "spotlight_harness_profile" "core_careful" {
  team_id = spotlight_team.core.id
  key     = "careful"
}

resource "spotlight_harness_profile" "core_thorough" {
  team_id = spotlight_team.core.id
  key     = "thorough"
}
`

const teamJudgeSet = `
resource "spotlight_team_judge" "core" {
  team_id = spotlight_team.core.id
  harness = "claude-code"
  profile = spotlight_harness_profile.core_careful.key
  model   = "claude-opus-5-5"
  effort  = "high"
}
`

func teamJudgeConfig(judge string) string {
	return acctest.Workspace + teamJudgeProfiles + judge
}

func teamJudgeImportID(state *terraform.State) (string, error) {
	return state.RootModule().Resources["spotlight_workspace.acme"].Primary.ID + "/core", nil
}

func TestTeamJudgeSetChangedAndImported(t *testing.T) {
	fake := fakeapi.New(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		CheckDestroy:             acctest.NoneLeft(fake, "team-judge", "harness-profile", "team", "workspace"),
		Steps: []resource.TestStep{
			{
				Config: teamJudgeConfig(teamJudgeSet),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(teamJudgeAddress, tfjsonpath.New("address"), knownvalue.StringExact("core")),
					statecheck.ExpectKnownValue(teamJudgeAddress, tfjsonpath.New("harness"), knownvalue.StringExact("claude-code")),
					statecheck.ExpectKnownValue(teamJudgeAddress, tfjsonpath.New("profile"), knownvalue.StringExact("careful")),
					statecheck.ExpectKnownValue(teamJudgeAddress, tfjsonpath.New("model"), knownvalue.StringExact("claude-opus-5-5")),
					statecheck.ExpectKnownValue(teamJudgeAddress, tfjsonpath.New("effort"), knownvalue.StringExact("high")),
					statecheck.ExpectKnownValue(teamJudgeAddress, tfjsonpath.New("version"), knownvalue.Int64Exact(1)),
				},
			},
			{
				Config:   teamJudgeConfig(teamJudgeSet),
				PlanOnly: true,
			},
			{
				ResourceName:      teamJudgeAddress,
				ImportState:       true,
				ImportStateIdFunc: teamJudgeImportID,
				ImportStateVerify: true,
			},
			{
				PreConfig: func() {
					fake.Change(fake.IDOf("team-judge", "core"), func(fields map[string]any) { fields["model"] = "claude-sonnet-4-5" })
				},
				Config: teamJudgeConfig(teamJudgeSet),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(teamJudgeAddress, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(teamJudgeAddress, tfjsonpath.New("model"), knownvalue.StringExact("claude-opus-5-5")),
				},
			},
			{
				Config: teamJudgeConfig(strings.NewReplacer(`"high"`, `"xhigh"`, "core_careful.key", "core_thorough.key", `"claude-code"`, `"codex"`).Replace(teamJudgeSet)),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(teamJudgeAddress, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(teamJudgeAddress, tfjsonpath.New("harness"), knownvalue.StringExact("codex")),
					statecheck.ExpectKnownValue(teamJudgeAddress, tfjsonpath.New("profile"), knownvalue.StringExact("thorough")),
					statecheck.ExpectKnownValue(teamJudgeAddress, tfjsonpath.New("effort"), knownvalue.StringExact("xhigh")),
				},
			},
		},
	})
}

func TestTeamJudgeMovesToAnotherTeamByReplacement(t *testing.T) {
	fake := fakeapi.New(t)

	platform := `
resource "spotlight_team" "platform" {
  workspace_id = spotlight_workspace.acme.id
  key          = "platform"
  name         = "Platform"
}

resource "spotlight_harness_profile" "platform_careful" {
  team_id = spotlight_team.platform.id
  key     = "careful"
}
`
	moved := strings.NewReplacer("spotlight_team.core.id", "spotlight_team.platform.id", "core_careful.key", "platform_careful.key").Replace(teamJudgeSet)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config: teamJudgeConfig(teamJudgeSet) + platform,
			},
			{
				Config: teamJudgeConfig(moved) + platform,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(teamJudgeAddress, plancheck.ResourceActionDestroyBeforeCreate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(teamJudgeAddress, tfjsonpath.New("address"), knownvalue.StringExact("platform")),
				},
			},
		},
	})
}

func TestTeamJudgeEffortIsCheckedAtPlan(t *testing.T) {
	fake := fakeapi.New(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config:      teamJudgeConfig(strings.Replace(teamJudgeSet, `"high"`, `"extreme"`, 1)),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)Attribute effort value must be one of`),
			},
		},
	})

	for _, each := range fake.Requests() {
		if strings.Contains(each.Path, "team-judges") {
			t.Errorf("the plan sent %s %s; an effort Spotlight does not know is refused before any request", each.Method, each.Path)
		}
	}
}

func TestTeamJudgeProblemsNameTheAttribute(t *testing.T) {
	for written, says := range map[string]string{
		strings.Replace(teamJudgeSet, "spotlight_harness_profile.core_careful.key", `"hasty"`, 1): `(?s)profile: The team has no harness profile hasty`,
		strings.Replace(teamJudgeSet, `"claude-code"`, `"gemini"`, 1):                             `(?s)harness: names no harness a runner can start`,
	} {
		fake := fakeapi.New(t)

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
			Steps: []resource.TestStep{
				{
					Config:      teamJudgeConfig(written),
					ExpectError: regexp.MustCompile(says),
				},
			},
		})
	}
}

func TestTeamJudgeIsOnePerTeam(t *testing.T) {
	fake := fakeapi.New(t)

	second := strings.Replace(teamJudgeSet, `"core"`, `"core_again"`, 1)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config:      teamJudgeConfig(teamJudgeSet + second),
				ExpectError: regexp.MustCompile(`(?s)There is already a team-judge at core.*Import it`),
			},
		},
	})
}

func TestTeamJudgeHoldsItsProfile(t *testing.T) {
	fake := fakeapi.New(t)
	seeded := acctest.Seed(t, fake)
	api, ctx := seeded.Client, t.Context()

	profile, err := api.CreateHarnessProfile(ctx, seeded.Core.ID, client.HarnessProfileInput{Key: "careful"})
	acctest.Must(t, err)
	judge, err := api.CreateTeamJudge(ctx, seeded.Core.ID, client.TeamJudgeInput{Harness: "claude-code", Profile: "careful", Model: "claude-opus-5-5", Effort: "high"})
	acctest.Must(t, err)

	if err := api.DeleteHarnessProfile(ctx, profile.ID, profile.Version); err == nil || !strings.Contains(err.Error(), "the team's judge profile") {
		t.Fatalf("deleting the judge's profile answered %v, want a refusal that names the judge", err)
	}

	acctest.Must(t, api.DeleteTeamJudge(ctx, judge.ID, judge.Version))
	acctest.Must(t, api.DeleteHarnessProfile(ctx, profile.ID, profile.Version))
}

func TestTeamJudgeWritesNeedTheConfigureScope(t *testing.T) {
	fake := fakeapi.New(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config: teamJudgeConfig(""),
			},
			{
				PreConfig:   func() { fake.Grant("secrets", "runners") },
				Config:      teamJudgeConfig(teamJudgeSet),
				ExpectError: regexp.MustCompile(`(?s)Not allowed to change the team-judge.*lacks the configure scope`),
			},
			{
				PreConfig: func() { fake.Grant("configure", "secrets", "runners") },
				Config:    teamJudgeConfig(""),
			},
		},
	})
}

func TestTeamJudgeImportsByIdentity(t *testing.T) {
	fake := fakeapi.New(t)

	resource.UnitTest(t, resource.TestCase{
		TerraformVersionChecks:   acctest.Identity,
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config:            teamJudgeConfig(teamJudgeSet),
				ConfigStateChecks: acctest.ExpectIdentity(teamJudgeAddress),
			},
			acctest.ImportedByIdentity(teamJudgeAddress),
		},
	})
}

func teamJudgeAccConfig(k acctest.Keys, effort string) string {
	return fmt.Sprintf(`
resource "spotlight_team" "acc" {
  workspace_id = local.workspace_id
  key          = %[1]q
  name         = "Terraform acceptance %[1]s"
}

resource "spotlight_harness_profile" "careful" {
  team_id = spotlight_team.acc.id
  key     = %[2]q
}

resource "spotlight_team_judge" "acc" {
  team_id = spotlight_team.acc.id
  harness = "claude-code"
  profile = spotlight_harness_profile.careful.key
  model   = "claude-opus-5-5"
  effort  = %[3]q
}
`, k.Team, k.Profile, effort)
}

func TestAccTeamJudge(t *testing.T) {
	cp := acctest.PreCheck(t)
	k := acctest.RandomKeys()
	cp.Sweep(t, k)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories(),
		CheckDestroy:             cp.NothingLeftButTheWorkspace(k),
		Steps: []resource.TestStep{
			{
				Config: acctest.AdoptedWorkspace(cp.Workspace) + teamJudgeAccConfig(k, "high"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("spotlight_team_judge.acc", "address", k.Team),
					resource.TestCheckResourceAttr("spotlight_team_judge.acc", "profile", k.Profile),
					resource.TestCheckResourceAttr("spotlight_team_judge.acc", "effort", "high"),
				),
			},
			{
				Config:           acctest.AdoptedWorkspace(cp.Workspace) + teamJudgeAccConfig(k, "high"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			},
			{
				Config: acctest.AdoptedWorkspace(cp.Workspace) + teamJudgeAccConfig(k, "max"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("spotlight_team_judge.acc", plancheck.ResourceActionUpdate),
				}},
			},
			{
				ResourceName:      "spotlight_team_judge.acc",
				ImportState:       true,
				ImportStateId:     acctest.ImportID(cp.Workspace.ID, k.Team),
				ImportStateVerify: true,
			},
			{
				Config: acctest.ReleasedWorkspace(cp.Workspace) + teamJudgeAccConfig(k, "max"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					acctest.ExpectForgotten("spotlight_workspace.acc"),
					plancheck.ExpectResourceAction("spotlight_team_judge.acc", plancheck.ResourceActionNoop),
				}},
			},
		},
	})
}
