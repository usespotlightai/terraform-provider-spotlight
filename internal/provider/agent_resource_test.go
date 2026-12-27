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
	"github.com/usespotlightai/terraform-provider-spotlight/internal/fakeapi"
)

const agentAddress = "spotlight_agent.core_juno"

const agentFull = `
resource "spotlight_agent" "core_juno" {
  team_id         = spotlight_team.core.id
  key             = "juno"
  name            = "Juno"
  role            = "Fixes flaky tests"
  prompt          = "Ask before you change the CI setup.\n"
  harness         = "codex"
  model           = "gpt-5-codex"
  effort          = "high"
  repositories    = ["acme/web", "acme/api"]
  tools           = ["sentry", "linear.comment"]
  monthly_ceiling = 80

  avatar {
    shape = "clover"
    color = "teal"
  }

  tasks {
    lines    = ["delivery"]
    file     = "propose"
    max_open = 3
  }

  routine {
    key         = "morning"
    cron        = "0 9 * * 1-5"
    instruction = "Report the flaky tests of yesterday."
  }

  routine {
    key         = "red-main"
    on          = "github.checks.failed"
    match       = { branch = "main" }
    instruction = "Find the change that broke it."
  }
}
`

const agentMinimal = `
resource "spotlight_agent" "core_juno" {
  team_id = spotlight_team.core.id
  key     = "juno"
  name    = "Juno"
}
`

const agentAsAnswered = `
resource "spotlight_agent" "core_juno" {
  team_id = spotlight_team.core.id
  key     = "juno"
  name    = "Juno"

  avatar {
    shape = "flower"
    color = "amber"
  }

  tasks {}
}
`

func agentImportID(state *terraform.State) (string, error) {
	return state.RootModule().Resources["spotlight_workspace.acme"].Primary.ID + "/core/juno", nil
}

func planned(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(agentAddress, action)}}
}

func TestAgentSetChangedAndReplaced(t *testing.T) {
	fake := fakeapi.New(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		CheckDestroy:             acctest.NoneLeft(fake, "agent", "team", "workspace"),
		Steps: []resource.TestStep{
			{
				Config: acctest.Workspace + agentFull,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(agentAddress, tfjsonpath.New("address"), knownvalue.StringExact("core/juno")),
					statecheck.ExpectKnownValue(agentAddress, tfjsonpath.New("managed_by"), knownvalue.StringExact("terraform")),
					statecheck.ExpectKnownValue(agentAddress, tfjsonpath.New("harness"), knownvalue.StringExact("codex")),
					statecheck.ExpectKnownValue(agentAddress, tfjsonpath.New("tasks").AtMapKey("file"), knownvalue.StringExact("propose")),
					statecheck.ExpectKnownValue(agentAddress, tfjsonpath.New("routine").AtSliceIndex(1).AtMapKey("match").AtMapKey("branch"), knownvalue.StringExact("main")),
				},
			},
			{
				Config:   acctest.Workspace + agentFull,
				PlanOnly: true,
			},
			{
				Config:           acctest.Workspace + strings.Replace(agentFull, `name            = "Juno"`, `name            = "Milo"`, 1),
				ConfigPlanChecks: planned(plancheck.ResourceActionUpdate),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(agentAddress, tfjsonpath.New("name"), knownvalue.StringExact("Milo")),
					statecheck.ExpectKnownValue(agentAddress, tfjsonpath.New("address"), knownvalue.StringExact("core/juno")),
				},
			},
			{
				PreConfig: func() {
					fake.Change(fake.IDOf("agent", "core/juno"), func(fields map[string]any) { fields["monthlyCeiling"] = 500 })
				},
				Config:           acctest.Workspace + agentFull,
				ConfigPlanChecks: planned(plancheck.ResourceActionUpdate),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(agentAddress, tfjsonpath.New("monthly_ceiling"), knownvalue.Int64Exact(80)),
				},
			},
			{
				Config:           acctest.Workspace + strings.Replace(agentFull, `"juno"`, `"milo"`, 1),
				ConfigPlanChecks: planned(plancheck.ResourceActionDestroyBeforeCreate),
			},
		},
	})
}

func TestAgentFillsWhatItLeavesOut(t *testing.T) {
	fake := fakeapi.New(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config: acctest.Workspace + agentMinimal,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(agentAddress, tfjsonpath.New("harness"), knownvalue.StringExact(fakeapi.FirstHarness)),
					statecheck.ExpectKnownValue(agentAddress, tfjsonpath.New("monthly_ceiling"), knownvalue.Int64Exact(50)),
					statecheck.ExpectKnownValue(agentAddress, tfjsonpath.New("repositories"), knownvalue.Null()),
					statecheck.ExpectKnownValue(agentAddress, tfjsonpath.New("tools"), knownvalue.SetSizeExact(0)),
				},
			},
			{
				Config:   acctest.Workspace + agentMinimal,
				PlanOnly: true,
			},
			{
				Config:           acctest.Workspace + agentAsAnswered,
				ConfigPlanChecks: planned(plancheck.ResourceActionUpdate),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(agentAddress, tfjsonpath.New("tasks").AtMapKey("file"), knownvalue.StringExact("automatic")),
					statecheck.ExpectKnownValue(agentAddress, tfjsonpath.New("tasks").AtMapKey("max_open"), knownvalue.Int64Exact(2)),
				},
			},
			{
				ResourceName:      agentAddress,
				ImportState:       true,
				ImportStateIdFunc: agentImportID,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAgentKeepsTheHarnessItGets(t *testing.T) {
	fake := fakeapi.New(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config: acctest.Workspace + strings.Replace(agentMinimal, `name    = "Juno"`, "name    = \"Juno\"\n  harness = \"codex\"", 1),
			},
			{
				Config:   acctest.Workspace + agentMinimal,
				PlanOnly: true,
			},
			{
				PreConfig: func() {
					fake.Change(fake.IDOf("agent", "core/juno"), func(fields map[string]any) { fields["harness"] = nil })
				},
				RefreshState: true,
			},
			{
				PreConfig: func() {
					fake.Change(fake.IDOf("agent", "core/juno"), func(fields map[string]any) { fields["harness"] = "cursor" })
				},
				Config:   acctest.Workspace + agentMinimal,
				PlanOnly: true,
			},
			{
				Config: acctest.Workspace + strings.Replace(agentMinimal, `name    = "Juno"`, `name    = "Milo"`, 1),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(agentAddress, tfjsonpath.New("harness"), knownvalue.StringExact("cursor")),
				},
			},
		},
	})
}

func TestAgentAddedInTheAppIsTakenOver(t *testing.T) {
	fake := fakeapi.New(t)

	takeOver := `
import {
  to = spotlight_agent.core_juno
  id = "${spotlight_workspace.acme.id}/core/juno"
}
`

	resource.UnitTest(t, resource.TestCase{
		TerraformVersionChecks:   acctest.Identity,
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config: acctest.Workspace + agentAsAnswered,
			},
			{
				Config: acctest.Workspace + `
removed {
  from = spotlight_agent.core_juno

  lifecycle {
    destroy = false
  }
}
`,
			},
			{
				PreConfig: func() {
					fake.Change(fake.IDOf("agent", "core/juno"), func(fields map[string]any) { fields["managedBy"] = "app" })
				},
				Config: acctest.Workspace + takeOver + agentAsAnswered,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(agentAddress, plancheck.ResourceActionUpdate),
					plancheck.ExpectKnownValue(agentAddress, tfjsonpath.New("managed_by"), knownvalue.StringExact("terraform")),
				}},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(agentAddress, tfjsonpath.New("managed_by"), knownvalue.StringExact("terraform")),
				},
			},
			{
				Config:   acctest.Workspace + takeOver + agentAsAnswered,
				PlanOnly: true,
			},
		},
	})
}

func TestAgentProblemsNameTheAttribute(t *testing.T) {
	fake := fakeapi.New(t)

	second := `
resource "spotlight_agent" "core_second" {
  team_id    = spotlight_team.core.id
  key        = "second"
  name       = "JUNO"
  depends_on = [spotlight_agent.core_juno]
}
`

	for written, says := range map[string]string{
		strings.Replace(agentFull, `= "Juno"`, `= "Juno Smith"`, 1): `must be one word that starts with a letter`,
		strings.Replace(agentFull, `= "Juno"`, `= "Everyone"`, 1):   `name: can’t be Everyone`,
		agentFull + second: `name: JUNO is the name of another agent in this\s+workspace`,
		strings.Replace(agentFull, `"codex"`, `"gemini"`, 1):                                                                   `harness: must be one of`,
		strings.Replace(agentFull, `"high"`, `"highest"`, 1):                                                                   `effort`,
		strings.Replace(agentFull, `"linear.comment"`, `"linear.comment.all"`, 1):                                              `must name an integration, as in sentry`,
		strings.Replace(agentFull, `"clover"`, `"circle"`, 1):                                                                  `avatar\.shape`,
		strings.Replace(agentFull, `shape = "clover"`, ``, 1):                                                                  `avatar\.shape`,
		strings.Replace(agentFull, `"propose"`, `"ask"`, 1):                                                                    `tasks\.file`,
		strings.Replace(agentFull, `max_open = 3`, `max_open = 21`, 1):                                                         `tasks\.max_open`,
		strings.Replace(agentFull, `monthly_ceiling = 80`, `monthly_ceiling = 0`, 1):                                           `monthly_ceiling`,
		strings.Replace(agentFull, `"0 9 * * 1-5"`, `"every day"`, 1):                                                          `routine\[0\]\.cron: is not a valid schedule`,
		strings.Replace(agentFull, `on          = "github.checks.failed"`, ``, 1):                                              `(?s)routine\[1\]\.(on|cron|match)`,
		strings.Replace(agentFull, `cron        = "0 9 * * 1-5"`, "cron = \"0 9 * * 1-5\"\n on = \"github.checks.failed\"", 1): `routine\[0\]\.(on|cron)`,
		strings.Replace(agentFull, `"red-main"`, `"morning"`, 1):                                                               `must name morning only once`,
	} {
		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
			Steps: []resource.TestStep{
				{
					Config:      acctest.Workspace + written,
					ExpectError: regexp.MustCompile(says),
				},
			},
		})
	}
}

func TestAgentWritesNeedTheConfigureScope(t *testing.T) {
	fake := fakeapi.New(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config: acctest.Workspace,
			},
			{
				PreConfig:   func() { fake.Grant("secrets", "runners") },
				Config:      acctest.Workspace + agentMinimal,
				ExpectError: regexp.MustCompile(`(?s)Not allowed to change the agent.*lacks the configure scope`),
			},
			{
				PreConfig: func() { fake.Grant("configure", "secrets", "runners") },
				Config:    acctest.Workspace,
			},
		},
	})
}

func TestAgentImportsByIdentity(t *testing.T) {
	fake := fakeapi.New(t)

	resource.UnitTest(t, resource.TestCase{
		TerraformVersionChecks:   acctest.Identity,
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config:            acctest.Workspace + agentAsAnswered,
				ConfigStateChecks: acctest.ExpectIdentity(agentAddress),
			},
			acctest.ImportedByIdentity(agentAddress),
		},
	})
}

func agentAccConfig(k acctest.Keys, name, ceiling string) string {
	return fmt.Sprintf(`
resource "spotlight_team" "acc" {
  workspace_id = local.workspace_id
  key          = %[1]q
  name         = "Terraform acceptance %[1]s"
}

resource "spotlight_agent" "juno" {
  team_id         = spotlight_team.acc.id
  key             = %[2]q
  name            = %[3]q
  role            = "Fixes flaky tests"
  prompt          = "Ask before you change the CI setup.\n"
  repositories    = ["acme/web", "acme/api"]
  tools           = ["sentry", "linear.comment"]
  monthly_ceiling = %[4]s

  avatar {
    shape = "clover"
    color = "teal"
  }

  tasks {
    lines = ["delivery"]
    file  = "propose"
  }

  routine {
    key         = "morning"
    cron        = "0 9 * * 1-5"
    timezone    = "Europe/Luxembourg"
    instruction = "Report the flaky tests of yesterday."
  }

  routine {
    key         = "red-main"
    on          = "github.checks.failed"
    match       = { branch = "main" }
    instruction = "Find the change that broke it."
  }
}
`, k.Team, k.Agent, name, ceiling)
}

func TestAccAgent(t *testing.T) {
	cp := acctest.PreCheck(t)
	k := acctest.RandomKeys()
	cp.Sweep(t, k)

	workspace := acctest.AdoptedWorkspace(cp.Workspace)
	address := "spotlight_agent.juno"

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories(),
		CheckDestroy:             cp.NothingLeftButTheWorkspace(k),
		Steps: []resource.TestStep{
			{
				Config: workspace + agentAccConfig(k, k.AgentName, "50"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, "address", k.Team+"/"+k.Agent),
					resource.TestCheckResourceAttr(address, "managed_by", "terraform"),
					resource.TestCheckResourceAttr(address, "tasks.max_open", "2"),
				),
			},
			{
				Config:           workspace + agentAccConfig(k, k.AgentName, "50"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			},
			{
				Config: workspace + agentAccConfig(k, k.AgentName+"b", "80"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
				}},
				Check: resource.TestCheckResourceAttr(address, "address", k.Team+"/"+k.Agent),
			},
			{
				ResourceName:      address,
				ImportState:       true,
				ImportStateId:     acctest.ImportID(cp.Workspace.ID, k.Team+"/"+k.Agent),
				ImportStateVerify: true,
			},
			{
				Config: acctest.ReleasedWorkspace(cp.Workspace) + agentAccConfig(k, k.AgentName+"b", "80"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					acctest.ExpectForgotten("spotlight_workspace.acc"),
					plancheck.ExpectResourceAction(address, plancheck.ResourceActionNoop),
				}},
			},
		},
	})
}
