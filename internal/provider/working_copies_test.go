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
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/usespotlightai/terraform-provider-spotlight/internal/acctest"
	"github.com/usespotlightai/terraform-provider-spotlight/internal/fakeapi"
)

const workingCopiesPool = "spotlight_runner_pool.ephemeral"

func poolKeeping(workingCopies string) string {
	return acctest.Workspace + fmt.Sprintf(`
resource "spotlight_runner_pool" "ephemeral" {
  workspace_id = spotlight_workspace.acme.id
  key          = "ephemeral"
  token        = "tok_pool_ephemeral_0123456789abcdefgh"
  %s
}
`, workingCopies)
}

func trustKeeping(workingCopies string) string {
	return acctest.Workspace + fmt.Sprintf(`
resource "spotlight_runner_trust" "cluster" {
  workspace_id = spotlight_workspace.acme.id
  key          = "production-cluster"
  issuer       = "https://oidc.example.com"
  subject      = "system:serviceaccount:spotlight:runner"
  %s
}
`, workingCopies)
}

func workspaceKeeping(workingCopies string) string {
	return acctest.Workspace + fmt.Sprintf(`
resource "spotlight_workspace_runners" "acme" {
  workspace_id = spotlight_workspace.acme.id
  %s
}
`, workingCopies)
}

func lineKeeping(workingCopies string) string {
	return acctest.Workspace + strings.Replace(lineMinimal, `  role    = "review"
`, `  role    = "review"
  `+workingCopies+`
`, 1)
}

func storeOf(store string) knownvalue.Check {
	return knownvalue.ObjectExact(map[string]knownvalue.Check{"store": knownvalue.StringExact(store)})
}

func TestAPoolKeepsWorkingCopiesInAStoreUntilItNamesNone(t *testing.T) {
	fake := fakeapi.New(t)
	kept := `working_copies = {
    store = "pando-eu"
    base  = "base-v1"
  }`

	resource.UnitTest(t, resource.TestCase{
		TerraformVersionChecks:   acctest.WriteOnly,
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config: poolKeeping(kept),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(workingCopiesPool, tfjsonpath.New("working_copies"), knownvalue.ObjectExact(map[string]knownvalue.Check{
						"store": knownvalue.StringExact("pando-eu"),
						"base":  knownvalue.StringExact("base-v1"),
					})),
				},
			},
			{
				Config:   poolKeeping(kept),
				PlanOnly: true,
			},
			{
				PreConfig: func() {
					fake.Change(fake.IDOf("runner-pool", "ephemeral"), func(fields map[string]any) {
						fields["workingCopies"] = nil
					})
				},
				Config: poolKeeping(kept),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(workingCopiesPool, plancheck.ResourceActionUpdate)},
				},
			},
			{
				Config: poolKeeping(""),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(workingCopiesPool, tfjsonpath.New("working_copies"), knownvalue.Null()),
				},
			},
			{
				Config:   poolKeeping(""),
				PlanOnly: true,
			},
		},
	})
}

func TestATrustKeepsWorkingCopiesInAStoreUntilItNamesNone(t *testing.T) {
	fake := fakeapi.New(t)
	kept := `working_copies = { store = "pando-eu" }`

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config: trustKeeping(kept),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(runnerTrustAddress, tfjsonpath.New("working_copies"), knownvalue.ObjectExact(map[string]knownvalue.Check{
						"store": knownvalue.StringExact("pando-eu"),
						"base":  knownvalue.Null(),
					})),
				},
			},
			{
				ResourceName:      runnerTrustAddress,
				ImportState:       true,
				ImportStateIdFunc: runnerTrustImportID,
				ImportStateVerify: true,
			},
			{
				PreConfig: func() {
					fake.Change(fake.IDOf("runner-trust", "production-cluster"), func(fields map[string]any) {
						fields["workingCopies"] = map[string]any{"store": "pando-us", "base": nil}
					})
				},
				Config: trustKeeping(kept),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(runnerTrustAddress, plancheck.ResourceActionUpdate)},
				},
			},
			{
				Config: trustKeeping(""),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(runnerTrustAddress, tfjsonpath.New("working_copies"), knownvalue.Null()),
				},
			},
			{
				Config:   trustKeeping(""),
				PlanOnly: true,
			},
		},
	})
}

func TestAPoolThatProvisionsKeepsNoWorkingCopies(t *testing.T) {
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fakeapi.New(t)),
		Steps: []resource.TestStep{
			{
				Config: acctest.Workspace + fmt.Sprintf(`
resource "spotlight_runner_pool" "ephemeral" {
  workspace_id = spotlight_workspace.acme.id
  key          = "ephemeral"

  provision = {
    url    = "https://provision.example.com/runs"
    secret = %q
  }

  working_copies = {
    store = "pando-eu"
  }
}
`, provisionFirst),
				ExpectError: regexp.MustCompile(`A pool that provisions keeps no working copies`),
			},
		},
	})
}

func TestAStoreNameIsCheckedBeforeItIsSent(t *testing.T) {
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fakeapi.New(t)),
		Steps: []resource.TestStep{
			{
				Config:      workspaceKeeping(`working_copies = { store = "-pando eu" }`),
				ExpectError: regexp.MustCompile(`(?s)working_copies.store must name the store`),
			},
		},
	})
}

func TestTheWorkspaceNamesTheStoreOfWorkOnNoLine(t *testing.T) {
	fake := fakeapi.New(t)
	kept := `working_copies = { store = "pando-eu" }`

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config: workspaceKeeping(kept),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(workspaceRunnersAddress, tfjsonpath.New("working_copies"), storeOf("pando-eu")),
				},
			},
			{
				ResourceName:      workspaceRunnersAddress,
				ImportState:       true,
				ImportStateIdFunc: workspaceRunnersImportID,
				ImportStateVerify: true,
			},
			{
				PreConfig: func() {
					fake.Change(fake.IDOf("workspace-runners", "acme"), func(fields map[string]any) {
						fields["workingCopies"] = nil
					})
				},
				Config: workspaceKeeping(kept),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(workspaceRunnersAddress, plancheck.ResourceActionUpdate)},
				},
			},
			{
				Config: workspaceKeeping(""),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(workspaceRunnersAddress, tfjsonpath.New("working_copies"), knownvalue.Null()),
				},
			},
			{
				Config:   workspaceKeeping(""),
				PlanOnly: true,
			},
		},
	})
}

func TestALineNamesTheStoreItsWorkingCopiesLiveIn(t *testing.T) {
	fake := fakeapi.New(t)
	kept := `working_copies = { store = "pando-eu" }`

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config: lineKeeping(kept),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("working_copies"), storeOf("pando-eu")),
				},
			},
			{
				ResourceName:      lineAddress,
				ImportState:       true,
				ImportStateIdFunc: lineImportID,
				ImportStateVerify: true,
			},
			{
				PreConfig: func() {
					fake.Change(fake.IDOf("line", "core/delivery"), func(fields map[string]any) {
						definition, ok := fields["definition"].(map[string]any)
						if !ok {
							t.Fatalf("the fake stores no definition: %v", fields)
						}
						delete(definition, "workingCopies")
					})
				},
				Config: lineKeeping(kept),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(lineAddress, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("working_copies"), storeOf("pando-eu")),
				},
			},
			{
				Config: lineKeeping(`working_copies = { store = "pando-us" }`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(lineAddress, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("working_copies"), storeOf("pando-us")),
				},
			},
			{
				Config: lineKeeping(""),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("working_copies"), knownvalue.Null()),
				},
			},
			{
				Config:   lineKeeping(""),
				PlanOnly: true,
			},
		},
	})
}
