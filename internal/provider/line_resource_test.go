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

const lineAddress = "spotlight_line.core_delivery"

const lineExported = `
resource "spotlight_line" "core_delivery" {
  team_id = spotlight_team.core.id
  key     = "delivery"
  name    = "Delivery"
  role    = "review"
  runners = ["vpc-internal", "linux"]

  warm_sandboxes = 2

  default_assignee = "ada@example.com"

  default_agent = "juno"

  repository {
    name  = "acme/api"
    image = "ghcr.io/acme/api-runner:main"
    setup = "npm ci"
  }

  station {
    key       = "backlog"
    name      = "Backlog"
    kind      = "backlog"
    color     = "#a3a8b0"
    diffs     = false
    decisions = false
    memories  = false
    tools     = []
    skills    = []
    passes_to = ["implementation"]
    ends      = false
  }

  station {
    key       = "implementation"
    name      = "Implementation"
    kind      = "work"
    color     = "#6d78d5"
    harness   = "claude-code"
    profile   = "careful"
    prompt    = "Implement the task.\n"
    check     = "npm test"
    diffs     = true
    decisions = true
    memories  = false
    tools     = ["linear.comment"]
    skills    = ["grafana"]
    runners   = ["gpu"]
    passes_to = ["code-review"]
    ends      = false

    judge {
      claims        = ["The change touches only files the task names."]
    }

    alert {
      measure  = "sent_back_rate"
      rises_by = 0.2
      over     = 20
    }

    alert {
      measure = "cost_per_run"
      above   = 5
      over    = 10
    }

    alert {
      measure  = "accepted_rate"
      falls_by = 0.1
      over     = 20
    }

    alert {
      measure = "merged_rate"
      below   = 0.4
      over    = 20
    }

    search {
      ceiling    = 20
      cooldown   = "12h"
      iterations = 4
      objective  = "cost"

      agent {
        harness = "claude-code"
        effort  = "high"
      }
    }
  }

  station {
    key       = "code-review"
    name      = "Code review"
    kind      = "work"
    color     = "#56b98d"
    diffs     = false
    decisions = false
    memories  = false
    tools     = []
    skills    = []
    passes_to = ["implementation"]
    ends      = true
  }

  station {
    key       = "completed"
    name      = "Completed"
    kind      = "completed"
    color     = "#3fa46a"
    diffs     = false
    decisions = false
    memories  = false
    tools     = []
    skills    = []
    passes_to = []
    ends      = false
  }

  reaction {
    happening = "github.checks.failed"
    from      = "implementation"
    to        = "implementation"
  }

  reviews {
    start   = "opened"
    mention = "@spotlight"
    label   = "spotlight"

    skip {
      spotlight = true
      drafts    = true
      authors   = ["dependabot[bot]", "renovate[bot]"]
    }
  }

  replay_check {
    max_regressions = 1
    ceiling         = 12.5
    currency        = "USD"
    min_gain        = 0.05
  }

  search {
    enabled         = true
    monthly_ceiling = 100
    currency        = "USD"
    ceiling         = 10
    period          = "7d"
    on_alert        = false
    cooldown        = "3d"
  }

  source {
    repository = "acme/platform"
    path       = "teams/core/delivery.tf"
  }
}
`

const lineMinimal = `
resource "spotlight_line" "core_delivery" {
  team_id = spotlight_team.core.id
  key     = "delivery"
  name    = "Delivery"
  role    = "review"

  station {
    key       = "backlog"
    name      = "Backlog"
    kind      = "backlog"
    passes_to = ["implementation"]
  }

  station {
    key     = "implementation"
    name    = "Implementation"
    harness = "claude-code"
  }

  station {
    key  = "completed"
    name = "Completed"
    kind = "completed"
  }

  reviews {
    start = "opened"

    skip {
      authors = ["renovate[bot]", "dependabot[bot]", "renovate[bot]"]
    }
  }
}
`

const lineGrown = `
resource "spotlight_line" "core_delivery" {
  team_id = spotlight_team.core.id
  key     = "delivery"
  name    = "Delivery"
  role    = "review"
  runners = ["vpc-internal"]

  station {
    key       = "backlog"
    name      = "Backlog"
    kind      = "backlog"
    passes_to = ["implementation"]
  }

  station {
    key       = "implementation"
    name      = "Implementation"
    harness   = "claude-code"
    passes_to = ["code-review"]
  }

  station {
    key       = "code-review"
    name      = "Code review"
    runners   = ["gpu"]
    passes_to = ["implementation"]
    ends      = true
  }

  station {
    key  = "completed"
    name = "Completed"
    kind = "completed"
  }

  reviews {
    start = "opened"

    skip {
      authors = ["renovate[bot]", "dependabot[bot]", "renovate[bot]"]
    }
  }
}
`

func lineImportID(state *terraform.State) (string, error) {
	workspace := state.RootModule().Resources["spotlight_workspace.acme"].Primary.ID

	return workspace + "/core/delivery", nil
}

func lineStation(at int, name string) tfjsonpath.Path {
	return tfjsonpath.New("station").AtSliceIndex(at).AtMapKey(name)
}

func lineRepository(name string, image, setup knownvalue.Check) knownvalue.Check {
	return knownvalue.ObjectExact(map[string]knownvalue.Check{
		"name":  knownvalue.StringExact(name),
		"image": image,
		"setup": setup,
	})
}

func lineAlert(measure, threshold string, value float64, over int64) knownvalue.Check {
	checks := map[string]knownvalue.Check{
		"measure":  knownvalue.StringExact(measure),
		"rises_by": knownvalue.Null(),
		"above":    knownvalue.Null(),
		"falls_by": knownvalue.Null(),
		"below":    knownvalue.Null(),
		"over":     knownvalue.Int64Exact(over),
	}
	checks[threshold] = knownvalue.Float64Exact(value)

	return knownvalue.ObjectExact(checks)
}

// A ceiling of 0 is one the line leaves out, which Spotlight sizes.
func lineReplayCheck(maxRegressions knownvalue.Check, ceiling float64, currency string, minGain float64) knownvalue.Check {
	var written knownvalue.Check = knownvalue.Null()
	if ceiling > 0 {
		written = knownvalue.Float64Exact(ceiling)
	}

	return knownvalue.ObjectExact(map[string]knownvalue.Check{
		"max_regressions": maxRegressions,
		"ceiling":         written,
		"currency":        knownvalue.StringExact(currency),
		"min_gain":        knownvalue.Float64Exact(minGain),
	})
}

func lineSource(repository, path string) knownvalue.Check {
	return knownvalue.ObjectExact(map[string]knownvalue.Check{
		"repository": knownvalue.StringExact(repository),
		"path":       knownvalue.StringExact(path),
	})
}

func TestLineExportedShapeRoundTrips(t *testing.T) {
	fake := fakeapi.New(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		CheckDestroy:             acctest.NoneLeft(fake, "line", "team", "workspace"),
		Steps: []resource.TestStep{
			{
				Config: acctest.Workspace + lineExported,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("address"), knownvalue.StringExact("core/delivery")),
					statecheck.ExpectKnownValue(lineAddress, lineStation(1, "passes_to"), knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("code-review")})),
					statecheck.ExpectKnownValue(lineAddress, lineStation(1, "profile"), knownvalue.StringExact("careful")),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("repository"), knownvalue.SetExact([]knownvalue.Check{
						lineRepository("acme/api", knownvalue.StringExact("ghcr.io/acme/api-runner:main"), knownvalue.StringExact("npm ci")),
					})),
					statecheck.ExpectKnownValue(lineAddress, lineStation(1, "runners"), knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("gpu")})),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("runners"), knownvalue.SetSizeExact(2)),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("warm_sandboxes"), knownvalue.Int64Exact(2)),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("default_assignee"), knownvalue.StringExact("ada@example.com")),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("default_agent"), knownvalue.StringExact("juno")),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("reaction"), knownvalue.SetSizeExact(1)),
					statecheck.ExpectKnownValue(lineAddress, lineStation(1, "judge").AtMapKey("pass_threshold"), knownvalue.Float64Exact(1)),
					statecheck.ExpectKnownValue(lineAddress, lineStation(1, "alert"), knownvalue.ListExact([]knownvalue.Check{
						lineAlert("sent_back_rate", "rises_by", 0.2, 20),
						lineAlert("cost_per_run", "above", 5, 10),
						lineAlert("accepted_rate", "falls_by", 0.1, 20),
						lineAlert("merged_rate", "below", 0.4, 20),
					})),
					statecheck.ExpectKnownValue(lineAddress, lineStation(2, "judge"), knownvalue.Null()),
					statecheck.ExpectKnownValue(lineAddress, lineStation(2, "alert"), knownvalue.ListSizeExact(0)),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("replay_check"), lineReplayCheck(knownvalue.Int64Exact(1), 12.5, "USD", 0.05)),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("source"), lineSource("acme/platform", "teams/core/delivery.tf")),
				},
			},
			{
				Config:   acctest.Workspace + lineExported,
				PlanOnly: true,
			},
			{
				ResourceName:      lineAddress,
				ImportState:       true,
				ImportStateIdFunc: lineImportID,
				ImportStateVerify: true,
			},
		},
	})
}

func TestLineFillsWhatItLeavesOutWithoutDrift(t *testing.T) {
	fake := fakeapi.New(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config: acctest.Workspace + lineMinimal,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, lineStation(0, "color"), knownvalue.StringExact("#a3a8b0")),
					statecheck.ExpectKnownValue(lineAddress, lineStation(1, "kind"), knownvalue.StringExact("work")),
					statecheck.ExpectKnownValue(lineAddress, lineStation(1, "diffs"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue(lineAddress, lineStation(1, "memories"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue(lineAddress, lineStation(2, "tools"), knownvalue.ListSizeExact(0)),
					statecheck.ExpectKnownValue(lineAddress, lineStation(2, "runners"), knownvalue.SetSizeExact(0)),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("runners"), knownvalue.SetSizeExact(0)),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("warm_sandboxes"), knownvalue.Int64Exact(0)),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("default_assignee"), knownvalue.Null()),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("default_agent"), knownvalue.Null()),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("reviews").AtMapKey("skip").AtMapKey("authors"), knownvalue.SetSizeExact(2)),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("reviews").AtMapKey("label"), knownvalue.StringExact("spotlight")),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("replay_check"), knownvalue.Null()),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("source"), knownvalue.Null()),
				},
			},
			{
				Config:   acctest.Workspace + lineMinimal,
				PlanOnly: true,
			},
			{
				Config: acctest.Workspace + lineGrown,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(lineAddress, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, lineStation(2, "color"), knownvalue.StringExact("#6d78d5")),
					statecheck.ExpectKnownValue(lineAddress, lineStation(3, "color"), knownvalue.StringExact("#3fa46a")),
					statecheck.ExpectKnownValue(lineAddress, lineStation(2, "runners"), knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("gpu")})),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("version"), knownvalue.Int64Exact(2)),
				},
			},
			{
				Config:   acctest.Workspace + lineGrown,
				PlanOnly: true,
			},
		},
	})
}

// lineSentRegressions checks the regression limit the last write of the line sent, or that it sent none.
func lineSentRegressions(fake *fakeapi.Server, want any) func(*terraform.State) error {
	return func(*terraform.State) error {
		var check map[string]any
		for _, each := range fake.Requests() {
			if strings.Contains(each.Path, "/lines") && each.Method != "GET" && each.Method != "DELETE" {
				check, _ = each.Body["replayCheck"].(map[string]any)
			}
		}
		if check == nil {
			return fmt.Errorf("no write of the line sent a replayCheck")
		}
		if got, sent := check["maxRegressions"]; sent != (want != nil) || (sent && got != want) {
			return fmt.Errorf("sent maxRegressions %v (sent: %t), want %v", got, sent, want)
		}

		return nil
	}
}

func TestLineLeavesAnUnwrittenRegressionLimitToSpotlight(t *testing.T) {
	fake := fakeapi.New(t)
	unwritten := lineChecked(`
  replay_check {
    ceiling = 12.5
  }
`)
	written := lineChecked(`
  replay_check {
    max_regressions = 0
    ceiling         = 12.5
  }
`)
	limit := tfjsonpath.New("replay_check").AtMapKey("max_regressions")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config:            unwritten,
				Check:             lineSentRegressions(fake, nil),
				ConfigStateChecks: []statecheck.StateCheck{statecheck.ExpectKnownValue(lineAddress, limit, knownvalue.Null())},
			},
			{Config: unwritten, PlanOnly: true},
			{
				Config: written,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(lineAddress, plancheck.ResourceActionUpdate)},
				},
				Check:             lineSentRegressions(fake, float64(0)),
				ConfigStateChecks: []statecheck.StateCheck{statecheck.ExpectKnownValue(lineAddress, limit, knownvalue.Int64Exact(0))},
			},
			{Config: written, PlanOnly: true},
			{
				RefreshState: true,
				Check:        resource.TestCheckResourceAttr(lineAddress, "replay_check.max_regressions", "0"),
			},
			{
				Config: unwritten,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(lineAddress, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(lineAddress, limit, knownvalue.Null()),
					},
				},
				Check:             lineSentRegressions(fake, nil),
				ConfigStateChecks: []statecheck.StateCheck{statecheck.ExpectKnownValue(lineAddress, limit, knownvalue.Null())},
			},
			{Config: unwritten, PlanOnly: true},
		},
	})
}

func TestLineStationDraftsMemories(t *testing.T) {
	fake := fakeapi.New(t)

	drafting := acctest.Workspace + `
resource "spotlight_line" "core_delivery" {
  team_id = spotlight_team.core.id
  key     = "delivery"
  name    = "Delivery"

  station {
    key      = "implementation"
    name     = "Implementation"
    memories = true
  }

  station {
    key  = "code-review"
    name = "Code review"
  }
}
`

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config: drafting,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, lineStation(0, "memories"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue(lineAddress, lineStation(1, "memories"), knownvalue.Bool(false)),
				},
			},
			{
				Config:   drafting,
				PlanOnly: true,
			},
		},
	})
}

func TestLineDriftIsPlannedBack(t *testing.T) {
	fake := fakeapi.New(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config: acctest.Workspace + lineMinimal,
			},
			{
				PreConfig: func() {
					fake.Change(fake.IDOf("line", "core/delivery"), func(fields map[string]any) {
						definition, ok := fields["definition"].(map[string]any)
						if !ok {
							t.Fatalf("the fake stores no definition: %v", fields)
						}
						definition["name"] = "Renamed in the web app"
					})
				},
				Config: acctest.Workspace + lineMinimal,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(lineAddress, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("name"), knownvalue.StringExact("Delivery")),
				},
			},
			{
				PreConfig: func() { fake.Delete(fake.IDOf("line", "core/delivery")) },
				Config:    acctest.Workspace + lineMinimal,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(lineAddress, plancheck.ResourceActionCreate)},
				},
			},
		},
	})
}

func TestLineProblemNamesTheStationAttribute(t *testing.T) {
	fake := fakeapi.New(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config: acctest.Workspace + `
resource "spotlight_line" "core_delivery" {
  team_id = spotlight_team.core.id
  key     = "delivery"
  name    = "Delivery"
  role    = "review"

  station {
    key  = "backlog"
    name = "Backlog"
  }

  station {
    key       = "implementation"
    name      = "Implementation"
    passes_to = ["nowhere"]
  }
}
`,
				ExpectError: regexp.MustCompile(`(?s)station\[1\]\.passes_to: names nowhere, which is not a station`),
			},
		},
	})
}

func lineRejected(t *testing.T, stations string, want *regexp.Regexp) {
	t.Helper()

	fake := fakeapi.New(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config: acctest.Workspace + `
resource "spotlight_line" "core_delivery" {
  team_id = spotlight_team.core.id
  key     = "delivery"
  name    = "Delivery"
` + stations + `
}
`,
				ExpectError: want,
			},
		},
	})
}

func TestLineRejectsAStationKeyRunsSayToHandOver(t *testing.T) {
	lineRejected(t, `
  station {
    key       = "backlog"
    name      = "Backlog"
    kind      = "backlog"
    passes_to = ["review"]
  }

  station {
    key  = "review"
    name = "Review"
  }
`, regexp.MustCompile(`(?s)station\[1\]\.key: cannot be review, which is reserved`))
}

func TestLinePassesOnlyToStationsWorkIsDoneAt(t *testing.T) {
	lineRejected(t, `
  station {
    key       = "backlog"
    name      = "Backlog"
    kind      = "backlog"
    passes_to = ["implementation"]
  }

  station {
    key       = "implementation"
    name      = "Implementation"
    passes_to = ["completed"]
  }

  station {
    key  = "completed"
    name = "Completed"
    kind = "completed"
  }
`, regexp.MustCompile(`(?s)station\[1\]\.passes_to: must pass to work stations`))
}

func TestLineReviewsOnlyInTheReviewRole(t *testing.T) {
	lineRejected(t, `
  role = "delivery"

  station {
    key  = "backlog"
    name = "Backlog"
    kind = "backlog"
  }

  reviews {
    start = "opened"
  }
`, regexp.MustCompile(`(?s)reviews: The delivery line reviews pull requests, which only a line whose\s+role is review does`))
}

func lineWorking(api string) string {
	return acctest.Workspace + `
resource "spotlight_line" "core_delivery" {
  team_id = spotlight_team.core.id
  key     = "delivery"
  name    = "Delivery"

  repository {
    name  = "acme/web"
    setup = "npm ci"
  }
` + api + `
  station {
    key   = "implementation"
    name  = "Implementation"
    check = "npm test"
    diffs = true
  }
}
`
}

func TestLineRepositoriesCarryTheImageAndSetup(t *testing.T) {
	fake := fakeapi.New(t)

	pinned := lineWorking(`
  repository {
    name  = "acme/api"
    image = "ghcr.io/acme/api-runner:main"
    setup = "go mod download"
  }
`)
	moved := lineWorking(`
  repository {
    name  = "acme/api"
    image = "ghcr.io/acme/api-runner:next"
    setup = "go mod download"
  }
`)
	plain := lineWorking(`
  repository {
    name  = "acme/api"
    setup = "go mod download"
  }
`)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		CheckDestroy:             acctest.NoneLeft(fake, "line", "team", "workspace"),
		Steps: []resource.TestStep{
			{
				Config: pinned,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("repository"), knownvalue.SetExact([]knownvalue.Check{
						lineRepository("acme/api", knownvalue.StringExact("ghcr.io/acme/api-runner:main"), knownvalue.StringExact("go mod download")),
						lineRepository("acme/web", knownvalue.Null(), knownvalue.StringExact("npm ci")),
					})),
				},
			},
			{
				Config:   pinned,
				PlanOnly: true,
			},
			{
				ResourceName:      lineAddress,
				ImportState:       true,
				ImportStateIdFunc: lineImportID,
				ImportStateVerify: true,
			},
			{
				Config: moved,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(lineAddress, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("repository"), knownvalue.SetPartial([]knownvalue.Check{
						lineRepository("acme/api", knownvalue.StringExact("ghcr.io/acme/api-runner:next"), knownvalue.StringExact("go mod download")),
					})),
				},
			},
			{
				Config: plain,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(lineAddress, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("repository"), knownvalue.SetPartial([]knownvalue.Check{
						lineRepository("acme/api", knownvalue.Null(), knownvalue.StringExact("go mod download")),
					})),
				},
			},
			{
				Config:   plain,
				PlanOnly: true,
			},
			{
				ResourceName:      lineAddress,
				ImportState:       true,
				ImportStateIdFunc: lineImportID,
				ImportStateVerify: true,
			},
		},
	})
}

func TestLineKeepsAScriptOfManyLines(t *testing.T) {
	fake := fakeapi.New(t)

	scripted := acctest.Workspace + `
resource "spotlight_line" "core_delivery" {
  team_id = spotlight_team.core.id
  key     = "delivery"
  name    = "Delivery"

  repository {
    name  = "acme/web"
    setup = <<-EOT
      set -e
      npm ci
      npm run build
    EOT
  }

  station {
    key   = "implementation"
    name  = "Implementation"
    check = <<-EOT
      set -e
      if [ -f GNUmakefile ]; then
        make check
      else
        npm test
      fi
    EOT
    diffs = true
  }
}
`

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		CheckDestroy:             acctest.NoneLeft(fake, "line", "team", "workspace"),
		Steps: []resource.TestStep{
			{
				Config: scripted,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("repository"), knownvalue.SetExact([]knownvalue.Check{
						lineRepository("acme/web", knownvalue.Null(), knownvalue.StringExact("set -e\nnpm ci\nnpm run build\n")),
					})),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("station").AtSliceIndex(0).AtMapKey("check"),
						knownvalue.StringExact("set -e\nif [ -f GNUmakefile ]; then\n  make check\nelse\n  npm test\nfi\n")),
				},
			},
			{
				Config:   scripted,
				PlanOnly: true,
			},
		},
	})
}

func TestLineRejectsACheckLongerThanTheLimitAtPlan(t *testing.T) {
	lineRejected(t, `
  station {
    key   = "implementation"
    name  = "Implementation"
    check = "`+strings.Repeat("x", 65537)+`"
  }
`, regexp.MustCompile(`(?s)station\[0\]\.check.*string length must be between 1 and 65536`))
}

func TestLineRunsInOneImage(t *testing.T) {
	lineRejected(t, `
  repository {
    name  = "acme/api"
    image = "ghcr.io/acme/api-runner:main"
  }

  repository {
    name  = "acme/web"
    image = "ghcr.io/acme/web-runner:main"
  }

  station {
    key  = "implementation"
    name = "Implementation"
  }
`, regexp.MustCompile(`(?s)repository: The delivery line works in repositories that A line runs every\s+station in one image`))
}

func TestLineRejectsAnImageThatIsNoReference(t *testing.T) {
	lineRejected(t, `
  repository {
    name  = "acme/api"
    image = "GHCR.io/Acme/API"
  }

  station {
    key  = "implementation"
    name = "Implementation"
  }
`, regexp.MustCompile(`(?s)repository: A runner image is named by a reference`))
}

func TestLineThatChecksLayersSetsUpEveryRepository(t *testing.T) {
	lineRejected(t, `
  repository {
    name = "acme/api"
  }

  station {
    key   = "implementation"
    name  = "Implementation"
    check = "npm test"
    diffs = true
  }
`, regexp.MustCompile(`(?s)repository: The delivery line has implementation, which checks its layers,\s+so\s+acme/api has to say how its checkout is made ready`))
}

func TestLineKeepsFromNoneToFiveWarmSandboxes(t *testing.T) {
	for _, warm := range []string{"-1", "6"} {
		lineCheckInvalid(t, `
  warm_sandboxes = `+warm+`
`, regexp.MustCompile(`(?s)warm_sandboxes.*between 0 and 5`))
	}
}

func TestLineChangesItsWarmSandboxesInPlace(t *testing.T) {
	fake := fakeapi.New(t)
	warm := func(count string) string {
		return acctest.Workspace + strings.Replace(lineExported, "warm_sandboxes = 2", "warm_sandboxes = "+count, 1)
	}
	changed := func(count string, want int64) resource.TestStep {
		return resource.TestStep{
			Config: warm(count),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(lineAddress, plancheck.ResourceActionUpdate)},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("warm_sandboxes"), knownvalue.Int64Exact(want)),
			},
		}
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{Config: warm("2")},
			changed("5", 5),
			{Config: warm("5"), PlanOnly: true},
			changed("0", 0),
			{Config: warm("0"), PlanOnly: true},
		},
	})
}

func TestLineDefaultAssigneeIsNotEmpty(t *testing.T) {
	lineCheckInvalid(t, `
  default_assignee = ""
`, regexp.MustCompile(`(?s)default_assignee.*at least 1`))
}

func TestLineRejectsADefaultAssigneeThatIsNotAnEmail(t *testing.T) {
	lineRejected(t, `
  default_assignee = "ada"

  station {
    key  = "implementation"
    name = "Implementation"
  }
`, regexp.MustCompile(`(?s)default_assignee: must be an email address`))
}

func TestLineChangesItsDefaultAssigneeInPlace(t *testing.T) {
	fake := fakeapi.New(t)
	assigned := func(line string) string {
		return acctest.Workspace + strings.Replace(lineExported, `default_assignee = "ada@example.com"`, line, 1)
	}
	changed := func(line string, want knownvalue.Check) resource.TestStep {
		return resource.TestStep{
			Config: assigned(line),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(lineAddress, plancheck.ResourceActionUpdate)},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("default_assignee"), want),
			},
		}
	}
	grace := `default_assignee = "grace@example.com"`

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{Config: assigned(`default_assignee = "ada@example.com"`)},
			changed(grace, knownvalue.StringExact("grace@example.com")),
			{Config: assigned(grace), PlanOnly: true},
			changed("", knownvalue.Null()),
			{Config: assigned(""), PlanOnly: true},
		},
	})
}

func TestLineDefaultAgentIsNotEmpty(t *testing.T) {
	lineCheckInvalid(t, `
  default_agent = ""
`, regexp.MustCompile(`(?s)default_agent.*at least 1`))
}

func TestLineRejectsADefaultAgentThatIsNoKey(t *testing.T) {
	lineRejected(t, `
  default_agent = "Juno the Second"

  station {
    key  = "implementation"
    name = "Implementation"
  }
`, regexp.MustCompile(`(?s)default_agent: must be the key of an agent`))
}

func TestLineChangesItsDefaultAgentInPlace(t *testing.T) {
	fake := fakeapi.New(t)
	lookedAfter := func(line string) string {
		return acctest.Workspace + strings.Replace(lineExported, `default_agent = "juno"`, line, 1)
	}
	changed := func(line string, want knownvalue.Check) resource.TestStep {
		return resource.TestStep{
			Config: lookedAfter(line),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(lineAddress, plancheck.ResourceActionUpdate)},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("default_agent"), want),
			},
		}
	}
	milo := `default_agent = "milo"`

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{Config: lookedAfter(`default_agent = "juno"`)},
			changed(milo, knownvalue.StringExact("milo")),
			{Config: lookedAfter(milo), PlanOnly: true},
			changed("", knownvalue.Null()),
			{Config: lookedAfter(""), PlanOnly: true},
		},
	})
}

func TestLineKeepsItsDefaultAgentWhenAnotherAttributeChanges(t *testing.T) {
	fake := fakeapi.New(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{Config: acctest.Workspace + lineExported},
			{
				Config: acctest.Workspace + strings.Replace(lineExported, `warm_sandboxes = 2`, `warm_sandboxes = 3`, 1),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("warm_sandboxes"), knownvalue.Int64Exact(3)),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("default_agent"), knownvalue.StringExact("juno")),
				},
			},
		},
	})
}

func TestLineImportsByIdentity(t *testing.T) {
	fake := fakeapi.New(t)

	resource.UnitTest(t, resource.TestCase{
		TerraformVersionChecks:   acctest.Identity,
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config:            acctest.Workspace + lineExported,
				ConfigStateChecks: acctest.ExpectIdentity(lineAddress),
			},
			acctest.ImportedByIdentity(lineAddress),
		},
	})
}

func lineJudged(station string) string {
	return acctest.Workspace + `
resource "spotlight_line" "core_delivery" {
  team_id = spotlight_team.core.id
  key     = "delivery"
  name    = "Delivery"

  station {
    key  = "implementation"
    name = "Implementation"
` + station + `
  }
}
`
}

func TestLineStationsJudgeAndAlert(t *testing.T) {
	fake := fakeapi.New(t)

	judged := lineJudged(`
    judge {
      claims        = ["The change touches only files the task names."]
    }

    alert {
      measure  = "sent_back_rate"
      rises_by = 0.2
      over     = 20
    }
`)
	retuned := lineJudged(`
    judge {
      claims = [
        "The change touches only files the task names.",
        "Every new function has a test.",
      ]
    }

    alert {
      measure = "failed_rate"
      above   = 0.1
      over    = 5
    }

    alert {
      measure  = "sent_back_rate"
      rises_by = 0.2
      over     = 20
    }

    alert {
      measure  = "accepted_rate"
      falls_by = 0.05
      over     = 20
    }

    alert {
      measure = "merged_rate"
      below   = 0
      over    = 20
    }
`)
	unjudged := lineJudged("")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		CheckDestroy:             acctest.NoneLeft(fake, "line", "team", "workspace"),
		Steps: []resource.TestStep{
			{
				Config: judged,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, lineStation(0, "judge"), knownvalue.ObjectExact(map[string]knownvalue.Check{
						"claims":         knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("The change touches only files the task names.")}),
						"pass_threshold": knownvalue.Float64Exact(1),
						"must_hold":      knownvalue.SetExact([]knownvalue.Check{}),
					})),
					statecheck.ExpectKnownValue(lineAddress, lineStation(0, "alert"), knownvalue.ListExact([]knownvalue.Check{
						lineAlert("sent_back_rate", "rises_by", 0.2, 20),
					})),
				},
			},
			{
				Config:   judged,
				PlanOnly: true,
			},
			{
				ResourceName:      lineAddress,
				ImportState:       true,
				ImportStateIdFunc: lineImportID,
				ImportStateVerify: true,
			},
			{
				Config: retuned,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(lineAddress, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, lineStation(0, "judge").AtMapKey("claims"), knownvalue.ListSizeExact(2)),
					statecheck.ExpectKnownValue(lineAddress, lineStation(0, "alert"), knownvalue.ListExact([]knownvalue.Check{
						lineAlert("failed_rate", "above", 0.1, 5),
						lineAlert("sent_back_rate", "rises_by", 0.2, 20),
						lineAlert("accepted_rate", "falls_by", 0.05, 20),
						lineAlert("merged_rate", "below", 0, 20),
					})),
				},
			},
			{
				Config:   retuned,
				PlanOnly: true,
			},
			{
				Config: unjudged,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(lineAddress, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, lineStation(0, "judge"), knownvalue.Null()),
					statecheck.ExpectKnownValue(lineAddress, lineStation(0, "alert"), knownvalue.ListSizeExact(0)),
				},
			},
			{
				Config:   unjudged,
				PlanOnly: true,
			},
			{
				ResourceName:      lineAddress,
				ImportState:       true,
				ImportStateIdFunc: lineImportID,
				ImportStateVerify: true,
			},
		},
	})
}

func TestLineJudgeChecksClaims(t *testing.T) {
	fake := fakeapi.New(t)

	claimed := lineJudged(`
    judge {
      claims = [
        "The change touches only files the task names.",
        "Every new function has a test.",
      ]
    }
`)
	lenient := lineJudged(`
    judge {
      claims = [
        "The change touches only files the task names.",
        "Every new function has a test.",
      ]
      pass_threshold = 0.5
    }
`)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		CheckDestroy:             acctest.NoneLeft(fake, "line", "team", "workspace"),
		Steps: []resource.TestStep{
			{
				Config: claimed,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, lineStation(0, "judge"), knownvalue.ObjectExact(map[string]knownvalue.Check{
						"claims": knownvalue.ListExact([]knownvalue.Check{
							knownvalue.StringExact("The change touches only files the task names."),
							knownvalue.StringExact("Every new function has a test."),
						}),
						"pass_threshold": knownvalue.Float64Exact(1),
						"must_hold":      knownvalue.SetExact([]knownvalue.Check{}),
					})),
				},
			},
			{
				Config:   claimed,
				PlanOnly: true,
			},
			{
				ResourceName:      lineAddress,
				ImportState:       true,
				ImportStateIdFunc: lineImportID,
				ImportStateVerify: true,
			},
			{
				Config: lenient,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(lineAddress, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, lineStation(0, "judge").AtMapKey("pass_threshold"), knownvalue.Float64Exact(0.5)),
				},
			},
			{
				Config:   lenient,
				PlanOnly: true,
			},
			{
				Config: claimed,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, lineStation(0, "judge").AtMapKey("pass_threshold"), knownvalue.Float64Exact(1)),
				},
			},
			{
				Config:   claimed,
				PlanOnly: true,
			},
		},
	})
}

func TestLineJudgeHoldsClaims(t *testing.T) {
	fake := fakeapi.New(t)

	holding := lineJudged(`
    judge {
      claims = [
        "The change touches only files the task names.",
        "Every new function has a test.",
        "The change adds a CHANGELOG entry.",
      ]
      pass_threshold = 0.5
      must_hold = [
        "The change adds a CHANGELOG entry.",
        "Every new function has a test.",
      ]
    }
`)
	plain := lineJudged(`
    judge {
      claims = [
        "The change touches only files the task names.",
        "Every new function has a test.",
        "The change adds a CHANGELOG entry.",
      ]
      pass_threshold = 0.5
    }
`)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		CheckDestroy:             acctest.NoneLeft(fake, "line", "team", "workspace"),
		Steps: []resource.TestStep{
			{
				Config: holding,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, lineStation(0, "judge").AtMapKey("must_hold"), knownvalue.SetExact([]knownvalue.Check{
						knownvalue.StringExact("Every new function has a test."),
						knownvalue.StringExact("The change adds a CHANGELOG entry."),
					})),
				},
			},
			{
				Config:   holding,
				PlanOnly: true,
			},
			{
				ResourceName:      lineAddress,
				ImportState:       true,
				ImportStateIdFunc: lineImportID,
				ImportStateVerify: true,
			},
			{
				Config: plain,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(lineAddress, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, lineStation(0, "judge").AtMapKey("must_hold"), knownvalue.SetExact([]knownvalue.Check{})),
				},
			},
			{
				Config:   plain,
				PlanOnly: true,
			},
		},
	})
}

func TestLineJudgeHoldsOnlyItsClaims(t *testing.T) {
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fakeapi.New(t)),
		Steps: []resource.TestStep{
			{
				Config: lineJudged(`
    judge {
      claims    = ["Every new function has a test."]
      must_hold = ["The change adds a CHANGELOG entry."]
    }
`),
				ExpectError: regexp.MustCompile(`(?s)must each be one of the claims,\s+once`),
			},
		},
	})
}

func TestLineJudgeIsNotEmpty(t *testing.T) {
	lineInvalid(t, `
    judge {}
`, regexp.MustCompile(`(?s)station\[0\]\.judge\.claims"?\s+must be specified`))
}

func TestLineJudgeSetsItsClaims(t *testing.T) {
	lineInvalid(t, `
    judge {
      pass_threshold = 0.5
    }
`, regexp.MustCompile(`(?s)station\[0\]\.judge\.claims"?\s+must be specified`))
}

func TestLineJudgePassThresholdIsAShare(t *testing.T) {
	lineInvalid(t, `
    judge {
      claims         = ["Every new function has a test."]
      pass_threshold = 1.5
    }
`, regexp.MustCompile(`(?s)station\[0\]\.judge\.pass_threshold must be greater than 0\s+and at most 1`))
}

func TestLineJudgePassThresholdIsAboveZero(t *testing.T) {
	lineInvalid(t, `
    judge {
      claims         = ["Every new function has a test."]
      pass_threshold = 0
    }
`, regexp.MustCompile(`(?s)station\[0\]\.judge\.pass_threshold must be greater than 0\s+and at most 1, got: 0`))
}

func TestLineJudgeClaimsAreFew(t *testing.T) {
	claims := make([]string, 21)
	for at := range claims {
		claims[at] = fmt.Sprintf("%q", fmt.Sprintf("Claim %d is true.", at))
	}

	lineInvalid(t, `
    judge {
      claims        = [`+strings.Join(claims, ", ")+`]
    }
`, regexp.MustCompile(`(?s)station\[0\]\.judge\.claims list must contain at least 1 elements and\s+at most 20`))
}

func TestLineJudgeClaimsAreShortAndNotEmpty(t *testing.T) {
	for _, claim := range []string{`""`, fmt.Sprintf("%q", strings.Repeat("a", 501))} {
		lineInvalid(t, `
    judge {
      claims        = [`+claim+`]
    }
`, regexp.MustCompile(`(?s)station\[0\]\.judge\.claims\[0\].*between 1 and 500`))
	}
}

func lineInvalid(t *testing.T, station string, want *regexp.Regexp) {
	t.Helper()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fakeapi.New(t)),
		Steps: []resource.TestStep{
			{
				Config:      lineJudged(station),
				PlanOnly:    true,
				ExpectError: want,
			},
		},
	})
}

func TestLineAlertWatchesAKnownMeasure(t *testing.T) {
	lineInvalid(t, `
    alert {
      measure  = "happiness"
      rises_by = 0.2
      over     = 20
    }
`, regexp.MustCompile(`(?s)station\[0\]\.alert\[0\]\.measure.*sent_back_rate`))
}

func TestLineAlertSetsExactlyOneThreshold(t *testing.T) {
	for _, alert := range []string{`
    alert {
      measure  = "merged_rate"
      rises_by = 0.2
      above    = 0.5
      over     = 20
    }
`, `
    alert {
      measure  = "accepted_rate"
      falls_by = 0.1
      below    = 0.4
      over     = 20
    }
`, `
    alert {
      measure = "merged_rate"
      over    = 20
    }
`} {
		lineInvalid(t, alert, regexp.MustCompile(`(?s)Invalid Attribute Combination.*falls_by`))
	}
}

func TestLineAlertThresholdsAreNotNegative(t *testing.T) {
	for _, threshold := range []string{"rises_by", "above", "falls_by", "below"} {
		lineInvalid(t, fmt.Sprintf(`
    alert {
      measure = "cost_per_run"
      %s = -1
      over    = 10
    }
`, threshold), regexp.MustCompile(`(?s)station\[0\]\.alert\[0\]\.`+threshold+`.*at least 0`))
	}
}

func TestLineAlertComparesAtLeastOneRun(t *testing.T) {
	lineInvalid(t, `
    alert {
      measure = "checks_failed_rate"
      above   = 0.1
      over    = 0
    }
`, regexp.MustCompile(`(?s)station\[0\]\.alert\[0\]\.over.*at least 1`))
}

func lineMaintained(stations, maintenance string) string {
	return acctest.Workspace + `
resource "spotlight_line" "core_delivery" {
  team_id = spotlight_team.core.id
  key     = "delivery"
  name    = "Delivery"
` + stations + maintenance + `
}
`
}

const lineOneWorkStation = `
  station {
    key       = "backlog"
    name      = "Backlog"
    kind      = "backlog"
    passes_to = ["implementation"]
  }

  station {
    key  = "implementation"
    name = "Implementation"
  }
`

const lineTwoWorkStations = `
  station {
    key       = "triage"
    name      = "Triage"
    passes_to = ["implementation"]
  }

  station {
    key  = "implementation"
    name = "Implementation"
  }
`

func lineMaintenanceOf(enabled bool, station knownvalue.Check, maxOpen int64, file string) knownvalue.Check {
	return lineMaintenanceSearchedOf(enabled, station, maxOpen, file, "automatic", knownvalue.Null())
}

func lineMaintenanceSearchedOf(enabled bool, station knownvalue.Check, maxOpen int64, file, search string, canary knownvalue.Check) knownvalue.Check {
	return lineMaintenanceOpenOf(enabled, station, maxOpen, 1, file, search, canary)
}

func lineMaintenanceOpenOf(enabled bool, station knownvalue.Check, maxOpen, searchMaxOpen int64, file, search string, canary knownvalue.Check) knownvalue.Check {
	return knownvalue.ObjectExact(map[string]knownvalue.Check{
		"enabled":         knownvalue.Bool(enabled),
		"station":         station,
		"max_open":        knownvalue.Int64Exact(maxOpen),
		"search_max_open": knownvalue.Int64Exact(searchMaxOpen),
		"file":            knownvalue.StringExact(file),
		"search":          knownvalue.StringExact(search),
		"canary":          canary,
	})
}

func TestLineMaintenance(t *testing.T) {
	fake := fakeapi.New(t)

	byDefault := lineMaintained(lineOneWorkStation, `
  maintenance {}
`)
	automatic := lineMaintained(lineOneWorkStation, `
  maintenance {
    station  = "implementation"
    max_open = 3
    file     = "automatic"
  }
`)
	unmaintained := lineMaintained(lineOneWorkStation, "")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		CheckDestroy:             acctest.NoneLeft(fake, "line", "team", "workspace"),
		Steps: []resource.TestStep{
			{
				Config: byDefault,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("maintenance"), lineMaintenanceOf(true, knownvalue.Null(), 2, "automatic")),
				},
			},
			{
				Config:   byDefault,
				PlanOnly: true,
			},
			{
				ResourceName:      lineAddress,
				ImportState:       true,
				ImportStateIdFunc: lineImportID,
				ImportStateVerify: true,
			},
			{
				Config: automatic,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(lineAddress, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("maintenance"), lineMaintenanceOf(true, knownvalue.StringExact("implementation"), 3, "automatic")),
				},
			},
			{
				Config:   automatic,
				PlanOnly: true,
			},
			{
				Config: unmaintained,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("maintenance"), knownvalue.Null()),
				},
			},
			{
				Config:   unmaintained,
				PlanOnly: true,
			},
		},
	})
}

func TestLineMaintenanceKeepsItsFiling(t *testing.T) {
	fake := fakeapi.New(t)

	asking := lineMaintained(lineOneWorkStation, `
  maintenance {
    file = "ask"
  }
`)
	leftOut := lineMaintained(lineOneWorkStation, `
  maintenance {
    max_open = 3
  }
`)
	unmaintained := lineMaintained(lineOneWorkStation, "")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		CheckDestroy:             acctest.NoneLeft(fake, "line", "team", "workspace"),
		Steps: []resource.TestStep{
			{
				Config: unmaintained,
			},
			{
				Config: leftOut,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("maintenance"), lineMaintenanceOf(true, knownvalue.Null(), 3, "automatic")),
				},
			},
			{
				Config: asking,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("maintenance"), lineMaintenanceOf(true, knownvalue.Null(), 2, "ask")),
				},
			},
			{
				Config: leftOut,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("maintenance"), lineMaintenanceOf(true, knownvalue.Null(), 3, "ask")),
				},
			},
			{
				Config:   leftOut,
				PlanOnly: true,
			},
		},
	})
}

func TestLineMaintenanceOffNeedsNoStation(t *testing.T) {
	fake := fakeapi.New(t)

	off := lineMaintained(lineTwoWorkStations, `
  maintenance {
    enabled = false
  }
`)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		CheckDestroy:             acctest.NoneLeft(fake, "line", "team", "workspace"),
		Steps: []resource.TestStep{
			{
				Config: off,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("maintenance"), lineMaintenanceOf(false, knownvalue.Null(), 2, "automatic")),
				},
			},
			{
				Config:   off,
				PlanOnly: true,
			},
		},
	})
}

func TestLineMaintenanceSearchAndCanary(t *testing.T) {
	fake := fakeapi.New(t)

	asked := lineMaintained(lineOneWorkStation, `
  maintenance {
    file   = "automatic"
    search = "ask"

    search_max_open = 3

    canary {
      share       = 0.5
      window      = "7d"
      margin      = 0.1
      harm_margin = 0.2
      on_pass     = "merge"
    }
  }
`)
	byDefault := lineMaintained(lineOneWorkStation, `
  maintenance {
    file = "automatic"
  }
`)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		CheckDestroy:             acctest.NoneLeft(fake, "line", "team", "workspace"),
		Steps: []resource.TestStep{
			{
				Config: asked,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("maintenance"), lineMaintenanceOpenOf(true, knownvalue.Null(), 2, 3, "automatic", "ask",
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							"enabled":     knownvalue.Bool(true),
							"share":       knownvalue.Float64Exact(0.5),
							"window":      knownvalue.StringExact("7d"),
							"margin":      knownvalue.Float64Exact(0.1),
							"harm_margin": knownvalue.Float64Exact(0.2),
							"on_pass":     knownvalue.StringExact("merge"),
						}))),
				},
			},
			{
				Config:   asked,
				PlanOnly: true,
			},
			{
				ResourceName:      lineAddress,
				ImportState:       true,
				ImportStateIdFunc: lineImportID,
				ImportStateVerify: true,
			},
			{
				Config: byDefault,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("maintenance"), lineMaintenanceSearchedOf(true, knownvalue.Null(), 2, "automatic", "automatic", knownvalue.Null())),
				},
			},
			{
				Config:   byDefault,
				PlanOnly: true,
			},
			{
				ResourceName:      lineAddress,
				ImportState:       true,
				ImportStateIdFunc: lineImportID,
				ImportStateVerify: true,
			},
		},
	})
}

// Spotlight leaves out a canary that is all defaults, so the block written with defaults stays as planned.
// Left out, the harm margin is planned as Spotlight sizes it, so a change of margin shows its value rather than one known after apply.
func TestLineMaintenanceCanaryPlansItsHarmMargin(t *testing.T) {
	fake := fakeapi.New(t)

	withMargin := func(margin string) string {
		return lineMaintained(lineOneWorkStation, `
  maintenance {
    canary {
      margin = `+margin+`
    }
  }
`)
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		CheckDestroy:             acctest.NoneLeft(fake, "line", "team", "workspace"),
		Steps: []resource.TestStep{
			{
				Config: withMargin("0.05"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectKnownValue(lineAddress, tfjsonpath.New("maintenance").AtMapKey("canary").AtMapKey("harm_margin"), knownvalue.Float64Exact(0.1))},
				},
			},
			{
				Config: withMargin("0.2"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectKnownValue(lineAddress, tfjsonpath.New("maintenance").AtMapKey("canary").AtMapKey("harm_margin"), knownvalue.Float64Exact(0.2))},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("maintenance").AtMapKey("canary").AtMapKey("harm_margin"), knownvalue.Float64Exact(0.2)),
				},
			},
			{
				Config:   withMargin("0.2"),
				PlanOnly: true,
			},
		},
	})
}

func TestLineMaintenanceCanaryWrittenWithDefaults(t *testing.T) {
	fake := fakeapi.New(t)

	written := lineMaintained(lineOneWorkStation, `
  maintenance {
    canary {
      enabled = true
    }
  }
`)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		CheckDestroy:             acctest.NoneLeft(fake, "line", "team", "workspace"),
		Steps: []resource.TestStep{
			{
				Config: written,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("maintenance").AtMapKey("canary"), knownvalue.ObjectExact(map[string]knownvalue.Check{
						"enabled":     knownvalue.Bool(true),
						"share":       knownvalue.Float64Exact(0.3),
						"window":      knownvalue.StringExact("14d"),
						"margin":      knownvalue.Float64Exact(0.05),
						"harm_margin": knownvalue.Float64Exact(0.1),
						"on_pass":     knownvalue.StringExact("suggest"),
					})),
				},
			},
			{
				RefreshState: true,
			},
			{
				Config:   written,
				PlanOnly: true,
			},
		},
	})
}

func lineMaintenanceInvalid(t *testing.T, config string, want *regexp.Regexp) {
	t.Helper()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fakeapi.New(t)),
		Steps: []resource.TestStep{
			{
				Config:      config,
				PlanOnly:    true,
				ExpectError: want,
			},
		},
	})
}

func TestLineMaintenanceOnWithoutAStationOnALineWithManyWorkStations(t *testing.T) {
	fake := fakeapi.New(t)

	on := lineMaintained(lineTwoWorkStations, `
  maintenance {}
`)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		CheckDestroy:             acctest.NoneLeft(fake, "line", "team", "workspace"),
		Steps: []resource.TestStep{
			{
				Config: on,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("maintenance"), lineMaintenanceOf(true, knownvalue.Null(), 2, "automatic")),
				},
			},
			{
				Config:   on,
				PlanOnly: true,
			},
		},
	})
}

func TestLineMaintenanceStationIsAWorkStation(t *testing.T) {
	lineMaintenanceInvalid(t, lineMaintained(lineOneWorkStation, `
  maintenance {
    station = "backlog"
  }
`), regexp.MustCompile(`(?s)Maintenance Station Is Not A Work Station.*names backlog`))
}

func TestLineMaintenanceFilesByAskingOrAutomatically(t *testing.T) {
	lineMaintenanceInvalid(t, lineMaintained(lineOneWorkStation, `
  maintenance {
    file = "sometimes"
  }
`), regexp.MustCompile(`(?s)maintenance\.file value must be one of`))
}

func TestLineMaintenanceSearchesByAskingOrAutomatically(t *testing.T) {
	lineMaintenanceInvalid(t, lineMaintained(lineOneWorkStation, `
  maintenance {
    search = "sometimes"
  }
`), regexp.MustCompile(`(?s)maintenance\.search value must be one of`))
}

func TestLineMaintenanceCanaryIsBounded(t *testing.T) {
	for setting, want := range map[string]string{
		`share = 0.1`:                            `maintenance\.canary\.share value must be between 0\.2`,
		`share = 0.6`:                            `maintenance\.canary\.share value must be between 0\.2`,
		`margin = 0`:                             `maintenance\.canary\.margin must be greater than 0 and at most 0\.25`,
		`margin = 0.3`:                           `maintenance\.canary\.margin must be greater than 0 and at most 0\.25`,
		`harm_margin = 0.3`:                      `maintenance\.canary\.harm_margin must be greater than 0 and at most 0\.25`,
		"margin = 0.2\n      harm_margin = 0.15": `(?s)Canary Harm Margin Below Its Margin.*must be at least .margin., 0\.2`,
		`harm_margin = 0.04`:                     `(?s)Canary Harm Margin Below Its Margin.*must be at least .margin., 0\.05`,
		`window = "2w"`:                          `Invalid Duration`,
		`on_pass = "never"`:                      `maintenance\.canary\.on_pass value must be one of`,
	} {
		lineMaintenanceInvalid(t, lineMaintained(lineOneWorkStation, `
  maintenance {
    canary {
      `+setting+`
    }
  }
`), regexp.MustCompile(`(?s)`+want))
	}
}

func TestLineMaintenanceKeepsAFewTasksOpen(t *testing.T) {
	for _, open := range []string{"0", "21"} {
		lineMaintenanceInvalid(t, lineMaintained(lineOneWorkStation, `
  maintenance {
    max_open = `+open+`
  }
`), regexp.MustCompile(`(?s)maintenance\.max_open value must be between 1 and 20`))
	}
}

func TestLineMaintenanceKeepsAFewSearchesOpen(t *testing.T) {
	for _, open := range []string{"0", "21"} {
		lineMaintenanceInvalid(t, lineMaintained(lineOneWorkStation, `
  maintenance {
    search_max_open = `+open+`
  }
`), regexp.MustCompile(`(?s)maintenance\.search_max_open value must be between 1 and 20`))
	}
}

func lineJudgedAccConfig(k acctest.Keys, passThreshold string, alert string) string {
	return fmt.Sprintf(`
resource "spotlight_team" "acc" {
  workspace_id = local.workspace_id
  key          = %[1]q
  name         = "Terraform acceptance %[1]s"
}

resource "spotlight_line" "delivery" {
  team_id = spotlight_team.acc.id
  key     = %[2]q
  name    = "Delivery"

  station {
    key       = "backlog"
    name      = "Backlog"
    kind      = "backlog"
    passes_to = ["implementation"]
  }

  station {
    key     = "implementation"
    name    = "Implementation"
    harness = "claude-code"
    prompt  = "Implement the task."

    judge {
      claims         = ["The change touches only files the task names."]
      pass_threshold = %[3]s
    }
%[4]s
  }

  station {
    key  = "completed"
    name = "Completed"
    kind = "completed"
  }
}
`, k.Team, k.Line, passThreshold, alert)
}

func TestAccLineStationJudgeAndAlerts(t *testing.T) {
	cp := acctest.PreCheck(t)
	k := acctest.RandomKeys()
	cp.Sweep(t, k)

	id := cp.Workspace.ID
	judged := acctest.AdoptedWorkspace(cp.Workspace) + lineJudgedAccConfig(k, "1", `
    alert {
      measure  = "sent_back_rate"
      rises_by = 0.2
      over     = 20
    }
`)
	retunedLine := lineJudgedAccConfig(k, "0.5", `
    alert {
      measure = "cost_per_run"
      above   = 2.5
      over    = 10
    }

    alert {
      measure  = "accepted_rate"
      falls_by = 0.1
      over     = 20
    }

    alert {
      measure = "merged_rate"
      below   = 0.4
      over    = 20
    }

    alert {
      measure  = "sent_back_rate"
      rises_by = 0.2
      over     = 20
    }
`)
	retuned := acctest.AdoptedWorkspace(cp.Workspace) + retunedLine

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories(),
		CheckDestroy:             cp.NothingLeftButTheWorkspace(k),
		Steps: []resource.TestStep{
			{
				Config: judged,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("spotlight_line.delivery", lineStation(1, "judge").AtMapKey("pass_threshold"), knownvalue.Float64Exact(1)),
					statecheck.ExpectKnownValue("spotlight_line.delivery", lineStation(1, "alert"), knownvalue.ListExact([]knownvalue.Check{
						lineAlert("sent_back_rate", "rises_by", 0.2, 20),
					})),
				},
			},
			{
				Config:           judged,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			},
			{
				Config: retuned,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("spotlight_line.delivery", plancheck.ResourceActionUpdate),
				}},
			},
			{
				Config:           retuned,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			},
			{
				ResourceName:      "spotlight_line.delivery",
				ImportState:       true,
				ImportStateId:     acctest.ImportID(id, k.Team+"/"+k.Line),
				ImportStateVerify: true,
			},
			{
				Config:           acctest.ReleasedWorkspace(cp.Workspace) + retunedLine,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{acctest.ExpectForgotten("spotlight_workspace.acc")}},
			},
		},
	})
}

func lineChecked(blocks string) string {
	return acctest.Workspace + `
resource "spotlight_line" "core_delivery" {
  team_id = spotlight_team.core.id
  key     = "delivery"
  name    = "Delivery"

  station {
    key  = "implementation"
    name = "Implementation"
  }
` + blocks + `
}
`
}

func TestLineReplayCheckAndSource(t *testing.T) {
	fake := fakeapi.New(t)

	defaulted := lineChecked(`
  replay_check {}

  source {
    repository = "acme/infra"
    path       = "spotlight/web.tf"
  }
`)
	tightened := lineChecked(`
  replay_check {
    max_regressions = 2
    ceiling         = 0.75
    currency        = "EUR"
    min_gain        = 0.1
  }

  source {
    repository = "acme/platform"
    path       = "teams/core/delivery.tf"
  }
`)
	unchecked := lineChecked("")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		CheckDestroy:             acctest.NoneLeft(fake, "line", "team", "workspace"),
		Steps: []resource.TestStep{
			{
				Config: defaulted,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("replay_check"), lineReplayCheck(knownvalue.Null(), 0, "USD", 0.05)),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("source"), lineSource("acme/infra", "spotlight/web.tf")),
				},
			},
			{
				Config:   defaulted,
				PlanOnly: true,
			},
			{
				ResourceName:      lineAddress,
				ImportState:       true,
				ImportStateIdFunc: lineImportID,
				ImportStateVerify: true,
			},
			{
				Config: tightened,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(lineAddress, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("replay_check"), lineReplayCheck(knownvalue.Int64Exact(2), 0.75, "EUR", 0.1)),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("source"), lineSource("acme/platform", "teams/core/delivery.tf")),
				},
			},
			{
				Config:   tightened,
				PlanOnly: true,
			},
			{
				Config: unchecked,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(lineAddress, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("replay_check"), knownvalue.Null()),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("source"), knownvalue.Null()),
				},
			},
			{
				Config:   unchecked,
				PlanOnly: true,
			},
			{
				ResourceName:      lineAddress,
				ImportState:       true,
				ImportStateIdFunc: lineImportID,
				ImportStateVerify: true,
			},
		},
	})
}

func lineCheckInvalid(t *testing.T, blocks string, want *regexp.Regexp) {
	t.Helper()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fakeapi.New(t)),
		Steps: []resource.TestStep{
			{
				Config:      lineChecked(blocks),
				PlanOnly:    true,
				ExpectError: want,
			},
		},
	})
}

func TestLineReplayCheckAllowsNoNegativeRegressions(t *testing.T) {
	lineCheckInvalid(t, `
  replay_check {
    max_regressions = -1
  }
`, regexp.MustCompile(`(?s)replay_check\.max_regressions.*at least 0`))
}

func TestLineReplayCheckCeilingIsAboveZeroAndAtMostAThousand(t *testing.T) {
	for _, ceiling := range []string{"0", "-5", "1000.5"} {
		lineCheckInvalid(t, `
  replay_check {
    ceiling = `+ceiling+`
  }
`, regexp.MustCompile(`(?s)replay_check\.ceiling must be greater than 0 and at\s+most 1000`))
	}
}

func TestLineReplayCheckMinGainIsAboveZeroAndAtMostOne(t *testing.T) {
	for _, gain := range []string{"0", "-0.1", "1.5"} {
		lineCheckInvalid(t, `
  replay_check {
    min_gain = `+gain+`
  }
`, regexp.MustCompile(`(?s)replay_check\.min_gain must be greater than 0 and at\s+most 1`))
	}
}

func TestLineReplayCheckCurrencyIsThreeCapitalLetters(t *testing.T) {
	for _, currency := range []string{"usd", "US", "EURO"} {
		lineCheckInvalid(t, fmt.Sprintf(`
  replay_check {
    currency = %q
  }
`, currency), regexp.MustCompile(`(?s)replay_check\.currency.*three-letter currency`))
	}
}

func TestLineSourceSetsItsRepositoryAndPath(t *testing.T) {
	lineCheckInvalid(t, `
  source {
    repository = "acme/infra"
  }
`, regexp.MustCompile(`(?s)source\.path.*must be specified`))
}

func TestLineSourceRepositoryIsOwnerAndName(t *testing.T) {
	for _, repository := range []string{"infra", "acme/infra/web", "acme/in fra"} {
		lineCheckInvalid(t, fmt.Sprintf(`
  source {
    repository = %q
    path       = "spotlight/web.tf"
  }
`, repository), regexp.MustCompile(`(?s)source\.repository.*owner/name`))
	}
}

func TestLineSourcePathIsATerraformFileInTheRepository(t *testing.T) {
	for _, path := range []string{"spotlight/web.yml", "/spotlight/web.tf", "spotlight/../web.tf", "./web.tf", "spotlight//web.tf", `spotlight\\web.tf`} {
		lineCheckInvalid(t, fmt.Sprintf(`
  source {
    repository = "acme/infra"
    path       = %q
  }
`, path), regexp.MustCompile(`(?s)source\.path.*Terraform file ending in \.tf`))
	}
}

func TestLineSourcePathMayContainDots(t *testing.T) {
	fake := fakeapi.New(t)

	dotted := lineChecked(`
  source {
    repository = "acme/infra.config"
    path       = "...shared/.spotlight/web.tf"
  }
`)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{
				Config: dotted,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("source"), lineSource("acme/infra.config", "...shared/.spotlight/web.tf")),
				},
			},
			{
				Config:   dotted,
				PlanOnly: true,
			},
		},
	})
}

func lineCheckedAccConfig(k acctest.Keys, blocks string) string {
	return fmt.Sprintf(`
resource "spotlight_team" "acc" {
  workspace_id = local.workspace_id
  key          = %[1]q
  name         = "Terraform acceptance %[1]s"
}

resource "spotlight_line" "delivery" {
  team_id = spotlight_team.acc.id
  key     = %[2]q
  name    = "Delivery"

  station {
    key       = "backlog"
    name      = "Backlog"
    kind      = "backlog"
    passes_to = ["implementation"]
  }

  station {
    key     = "implementation"
    name    = "Implementation"
    harness = "claude-code"
    prompt  = "Implement the task."
  }

  station {
    key  = "completed"
    name = "Completed"
    kind = "completed"
  }
%[3]s
}
`, k.Team, k.Line, blocks)
}

func TestAccLineReplayCheckAndSource(t *testing.T) {
	cp := acctest.PreCheck(t)
	k := acctest.RandomKeys()
	cp.Sweep(t, k)

	id := cp.Workspace.ID
	defaulted := acctest.AdoptedWorkspace(cp.Workspace) + lineCheckedAccConfig(k, `
  replay_check {}

  source {
    repository = "acme/infra"
    path       = "spotlight/web.tf"
  }
`)
	tightenedLine := lineCheckedAccConfig(k, `
  replay_check {
    max_regressions = 2
    ceiling         = 12.5
    currency        = "EUR"
    min_gain        = 0.1
  }
`)
	tightened := acctest.AdoptedWorkspace(cp.Workspace) + tightenedLine

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories(),
		CheckDestroy:             cp.NothingLeftButTheWorkspace(k),
		Steps: []resource.TestStep{
			{
				Config: defaulted,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("spotlight_line.delivery", tfjsonpath.New("replay_check"), lineReplayCheck(knownvalue.Null(), 0, "USD", 0.05)),
					statecheck.ExpectKnownValue("spotlight_line.delivery", tfjsonpath.New("source"), lineSource("acme/infra", "spotlight/web.tf")),
				},
			},
			{
				Config:           defaulted,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			},
			{
				ResourceName:      "spotlight_line.delivery",
				ImportState:       true,
				ImportStateId:     acctest.ImportID(id, k.Team+"/"+k.Line),
				ImportStateVerify: true,
			},
			{
				Config: tightened,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("spotlight_line.delivery", plancheck.ResourceActionUpdate),
				}},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("spotlight_line.delivery", tfjsonpath.New("replay_check"), lineReplayCheck(knownvalue.Int64Exact(2), 12.5, "EUR", 0.1)),
					statecheck.ExpectKnownValue("spotlight_line.delivery", tfjsonpath.New("source"), knownvalue.Null()),
				},
			},
			{
				Config:           tightened,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			},
			{
				ResourceName:      "spotlight_line.delivery",
				ImportState:       true,
				ImportStateId:     acctest.ImportID(id, k.Team+"/"+k.Line),
				ImportStateVerify: true,
			},
			{
				Config:           acctest.ReleasedWorkspace(cp.Workspace) + tightenedLine,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{acctest.ExpectForgotten("spotlight_workspace.acc")}},
			},
		},
	})
}

func lineSearchedAt(station, line string) string {
	return acctest.Workspace + `
resource "spotlight_line" "core_delivery" {
  team_id = spotlight_team.core.id
  key     = "delivery"
  name    = "Delivery"

  station {
    key       = "backlog"
    name      = "Backlog"
    kind      = "backlog"
    passes_to = ["implementation"]
  }

  station {
    key  = "implementation"
    name = "Implementation"
` + station + `
  }

  station {
    key  = "completed"
    name = "Completed"
    kind = "completed"
  }
` + line + `
}
`
}

// A monthly ceiling of 0 stands for one left out, which Spotlight sizes.
func lineSearch(enabled bool, monthlyCeiling float64, currency string, ceiling float64, period string, onAlert bool, cooldown string, requestsPerDay int64) knownvalue.Check {
	return lineSearchGated(enabled, monthlyCeiling, currency, ceiling, period, onAlert, cooldown, requestsPerDay, lineSearchGates{0.25, 6, 21})
}

// What a pattern search's gates are sized by: the catastrophe margin of gate (b), and the new tasks gate (a) waits for and for how many days.
type lineSearchGates struct {
	catastropheMargin float64
	gateTasks         int64
	gateWaitDays      int64
}

func lineSearchGated(enabled bool, monthlyCeiling float64, currency string, ceiling float64, period string, onAlert bool, cooldown string, requestsPerDay int64, gates lineSearchGates) knownvalue.Check {
	var monthly knownvalue.Check = knownvalue.Null()
	if monthlyCeiling > 0 {
		monthly = knownvalue.Float64Exact(monthlyCeiling)
	}
	var perSearch knownvalue.Check = knownvalue.Null()
	if ceiling > 0 {
		perSearch = knownvalue.Float64Exact(ceiling)
	}

	return knownvalue.ObjectExact(map[string]knownvalue.Check{
		"enabled":                knownvalue.Bool(enabled),
		"monthly_ceiling":        monthly,
		"canary_monthly_ceiling": knownvalue.Null(),
		"currency":               knownvalue.StringExact(currency),
		"ceiling":                perSearch,
		"period":                 knownvalue.StringExact(period),
		"on_alert":               knownvalue.Bool(onAlert),
		"cooldown":               knownvalue.StringExact(cooldown),
		"requests_per_day":       knownvalue.Int64Exact(requestsPerDay),
		"catastrophe_margin":     knownvalue.Float64Exact(gates.catastropheMargin),
		"gate_tasks":             knownvalue.Int64Exact(gates.gateTasks),
		"gate_wait_days":         knownvalue.Int64Exact(gates.gateWaitDays),
	})
}

func TestLineSearchPolicy(t *testing.T) {
	fake := fakeapi.New(t)

	defaulted := lineSearchedAt("", `
  search {}
`)
	tuned := lineSearchedAt(`
    search {
      enabled          = false
      ceiling          = 25
      cooldown         = "12h"
      iterations       = 4
      objective        = "cost"
      requests_per_day = 5

      agent {
        harness = "claude-code"
        effort  = "high"
      }
    }
`, `
  search {
    enabled          = false
    monthly_ceiling  = 120
    ceiling          = 15
    currency         = "EUR"
    period           = "36h"
    on_alert         = false
    cooldown         = "1d"
    requests_per_day = 8

    catastrophe_margin = 0.2
    gate_tasks         = 8
    gate_wait_days     = 28
  }
`)
	unset := lineSearchedAt("", "")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		CheckDestroy:             acctest.NoneLeft(fake, "line", "team", "workspace"),
		Steps: []resource.TestStep{
			{
				Config: defaulted,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("search"), lineSearch(true, 0, "USD", 0, "7d", true, "3d", 3)),
					statecheck.ExpectKnownValue(lineAddress, lineStation(1, "search"), knownvalue.Null()),
				},
			},
			{
				Config:   defaulted,
				PlanOnly: true,
			},
			{
				ResourceName:      lineAddress,
				ImportState:       true,
				ImportStateIdFunc: lineImportID,
				ImportStateVerify: true,
			},
			{
				Config: tuned,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(lineAddress, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("search"), lineSearchGated(false, 120, "EUR", 15, "36h", false, "1d", 8, lineSearchGates{0.2, 8, 28})),
					statecheck.ExpectKnownValue(lineAddress, lineStation(1, "search"), knownvalue.ObjectExact(map[string]knownvalue.Check{
						"enabled":          knownvalue.Bool(false),
						"ceiling":          knownvalue.Float64Exact(25),
						"period":           knownvalue.Null(),
						"on_alert":         knownvalue.Null(),
						"cooldown":         knownvalue.StringExact("12h"),
						"iterations":       knownvalue.Int64Exact(4),
						"repeats":          knownvalue.Null(),
						"objective":        knownvalue.StringExact("cost"),
						"requests_per_day": knownvalue.Int64Exact(5),
						"agent": knownvalue.ObjectExact(map[string]knownvalue.Check{
							"harness": knownvalue.StringExact("claude-code"),
							"model":   knownvalue.Null(),
							"effort":  knownvalue.StringExact("high"),
						}),
					})),
				},
			},
			{
				Config:   tuned,
				PlanOnly: true,
			},
			{
				ResourceName:      lineAddress,
				ImportState:       true,
				ImportStateIdFunc: lineImportID,
				ImportStateVerify: true,
			},
			{
				Config: unset,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(lineAddress, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("search"), knownvalue.Null()),
					statecheck.ExpectKnownValue(lineAddress, lineStation(1, "search"), knownvalue.Null()),
				},
			},
			{
				Config:   unset,
				PlanOnly: true,
			},
			{
				ResourceName:      lineAddress,
				ImportState:       true,
				ImportStateIdFunc: lineImportID,
				ImportStateVerify: true,
			},
		},
	})
}

func lineSearchInvalid(t *testing.T, station, line string, want *regexp.Regexp) {
	t.Helper()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fakeapi.New(t)),
		Steps: []resource.TestStep{
			{
				Config:      lineSearchedAt(station, line),
				ExpectError: want,
			},
		},
	})
}

func TestLineSearchDurationIsFromAnHourToAYear(t *testing.T) {
	for _, period := range []string{"30m", "366d", "weekly", "1.5d"} {
		lineSearchInvalid(t, "", fmt.Sprintf(`
  search {
    period = %q
  }
`, period), regexp.MustCompile(`(?s)Invalid Duration.*period = `))
	}
}

func TestLineSearchCeilingIsAtMostTheMonthlyCeiling(t *testing.T) {
	lineSearchInvalid(t, "", `
  search {
    monthly_ceiling = 5
    ceiling         = 6
  }
`, regexp.MustCompile(`(?s)Search Ceiling Above The Monthly Ceiling.*monthly_ceiling`))
}

func TestLineSearchLeavesTheCeilingOutUnderASmallMonth(t *testing.T) {
	fake := fakeapi.New(t)
	small := lineSearchedAt("", `
  search {
    monthly_ceiling        = 5
    canary_monthly_ceiling = 8
  }
`)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		CheckDestroy:             acctest.NoneLeft(fake, "line", "team", "workspace"),
		Steps: []resource.TestStep{
			{
				Config: small,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("search").AtMapKey("ceiling"), knownvalue.Null()),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("search").AtMapKey("monthly_ceiling"), knownvalue.Float64Exact(5)),
				},
			},
			{
				Config:   small,
				PlanOnly: true,
			},
		},
	})
}

// A line that holds the old default of 10 keeps it on refresh, and leaving it out plans one update to a sized ceiling.
func TestLineKeepsAnOldDefaultCeilingUntilItIsLeftOut(t *testing.T) {
	fake := fakeapi.New(t)
	held := lineChecked(`
  replay_check {
    ceiling = 10
  }

  source {
    repository = "acme/infra"
    path       = "spotlight/web.tf"
  }
`)
	leftOut := lineChecked(`
  replay_check {}

  source {
    repository = "acme/infra"
    path       = "spotlight/web.tf"
  }
`)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		CheckDestroy:             acctest.NoneLeft(fake, "line", "team", "workspace"),
		Steps: []resource.TestStep{
			{Config: held},
			{
				RefreshState: true,
				Check:        resource.TestCheckResourceAttr(lineAddress, "replay_check.ceiling", "10"),
			},
			{
				Config:   held,
				PlanOnly: true,
			},
			{
				Config: leftOut,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(lineAddress, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("replay_check").AtMapKey("ceiling"), knownvalue.Null()),
				},
			},
			{
				Config:   leftOut,
				PlanOnly: true,
			},
		},
	})
}

func TestLineStationSearchCeilingIsAtMostTheLinesMonthlyCeiling(t *testing.T) {
	lineSearchInvalid(t, `
    search {
      ceiling = 160
    }
`, "", regexp.MustCompile(`(?s)station\[1\]\.search\.ceiling.*monthly ceiling`))
}

func TestLineSearchKeepsAWrittenCanaryMonthlyCeiling(t *testing.T) {
	fake := fakeapi.New(t)
	written := lineSearchedAt("", `
  search {
    ceiling                = 20
    canary_monthly_ceiling = 30
  }
`)
	sized := lineSearchedAt("", `
  search {
    ceiling = 20
  }
`)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		CheckDestroy:             acctest.NoneLeft(fake, "line", "team", "workspace"),
		Steps: []resource.TestStep{
			{
				Config: written,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("search").AtMapKey("canary_monthly_ceiling"), knownvalue.Float64Exact(30)),
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("search").AtMapKey("monthly_ceiling"), knownvalue.Null()),
				},
			},
			{
				Config:   written,
				PlanOnly: true,
			},
			{
				Config: sized,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lineAddress, tfjsonpath.New("search").AtMapKey("canary_monthly_ceiling"), knownvalue.Null()),
				},
			},
			{
				Config:   sized,
				PlanOnly: true,
			},
		},
	})
}

func TestLineSearchCeilingIsAtMostAWrittenCanaryMonthlyCeiling(t *testing.T) {
	lineSearchInvalid(t, "", `
  search {
    ceiling                = 30
    canary_monthly_ceiling = 20
  }
`, regexp.MustCompile(`(?s)Search Ceiling Above The Canary Monthly Ceiling.*canary_monthly_ceiling`))
}

func TestLineSearchCeilingIsAtMostTheLeastSizedMonthlyCeiling(t *testing.T) {
	lineSearchInvalid(t, "", `
  search {
    ceiling = 160
  }
`, regexp.MustCompile(`(?s)Search Ceiling Above The Monthly Ceiling.*150, the least\s+.monthly_ceiling. Spotlight sizes`))
}

func TestLineSearchCooldownIsAtMostThePeriod(t *testing.T) {
	lineSearchInvalid(t, "", `
  search {
    period = "2d"
  }
`, regexp.MustCompile(`(?s)Search Cooldown Longer Than The Period.*period`))
}

func TestLineStationSearchCooldownIsAtMostItsPeriod(t *testing.T) {
	lineSearchInvalid(t, `
    search {
      period = "1d"
    }
`, "", regexp.MustCompile(`(?s)station\[1\]\.search\.cooldown.*period`))
}

func TestLineStationEffortIsALevel(t *testing.T) {
	lineSearchInvalid(t, `
    effort = "huge"
`, "", regexp.MustCompile(`(?s)effort.*value must be one of`))
	lineSearchInvalid(t, `
    search {
      agent {
        harness = "claude-code"
        effort  = "huge"
      }
    }
`, "", regexp.MustCompile(`(?s)effort.*value must be one of`))
}

func TestLineStationSearchCountsAreInRange(t *testing.T) {
	for setting, want := range map[string]string{
		"iterations = 11":       `station\[1\]\.search\.iterations`,
		"repeats = 6":           `station\[1\]\.search\.repeats`,
		`objective = "speed"`:   `station\[1\]\.search\.objective`,
		"requests_per_day = 0":  `station\[1\]\.search\.requests_per_day`,
		"requests_per_day = 21": `station\[1\]\.search\.requests_per_day`,
	} {
		lineSearchInvalid(t, fmt.Sprintf(`
    search {
      %s
    }
`, setting), "", regexp.MustCompile(`(?s)`+want))
	}
}

func TestLineSearchGatesAreBounded(t *testing.T) {
	for setting, want := range map[string]string{
		"catastrophe_margin = 0":   `search\.catastrophe_margin`,
		"catastrophe_margin = 1.5": `search\.catastrophe_margin`,
		"gate_tasks = 0":           `search\.gate_tasks.*between 1 and 30`,
		"gate_tasks = 31":          `search\.gate_tasks.*between 1 and 30`,
		"gate_wait_days = 0":       `search\.gate_wait_days.*between 1 and 90`,
		"gate_wait_days = 91":      `search\.gate_wait_days.*between 1 and 90`,
	} {
		lineSearchInvalid(t, "", fmt.Sprintf(`
  search {
    %s
  }
`, setting), regexp.MustCompile(`(?s)`+want))
	}
}

func TestLineSearchRequestsPerDayIsFromOneToTwenty(t *testing.T) {
	for _, perDay := range []int{0, 21} {
		lineSearchInvalid(t, "", fmt.Sprintf(`
  search {
    requests_per_day = %d
  }
`, perDay), regexp.MustCompile(`(?s)search\.requests_per_day.*between 1 and 20`))
	}
}

func TestLineStationSearchAgentSetsItsHarness(t *testing.T) {
	lineSearchInvalid(t, `
    search {
      agent {
        model = "opus"
      }
    }
`, "", regexp.MustCompile(`(?s)station\[1\]\.search\.agent.*harness`))
}

func TestAccLineSearchPolicy(t *testing.T) {
	cp := acctest.PreCheck(t)
	k := acctest.RandomKeys()
	cp.Sweep(t, k)

	id := cp.Workspace.ID
	tunedLine := lineCheckedAccConfig(k, `
  search {
    monthly_ceiling = 120
    currency        = "EUR"
    period          = "36h"
    on_alert        = false
    cooldown        = "1d"
  }
`)
	tuned := acctest.AdoptedWorkspace(cp.Workspace) + tunedLine
	unset := acctest.AdoptedWorkspace(cp.Workspace) + lineCheckedAccConfig(k, "")
	written := acctest.AdoptedWorkspace(cp.Workspace) + lineCheckedAccConfig(k, `
  search {}
`)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories(),
		CheckDestroy:             cp.NothingLeftButTheWorkspace(k),
		Steps: []resource.TestStep{
			{
				Config: unset,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("spotlight_line.delivery", tfjsonpath.New("search"), knownvalue.Null()),
				},
			},
			{
				Config:           unset,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			},
			{
				ResourceName:      "spotlight_line.delivery",
				ImportState:       true,
				ImportStateId:     acctest.ImportID(id, k.Team+"/"+k.Line),
				ImportStateVerify: true,
			},
			{
				Config: written,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("spotlight_line.delivery", tfjsonpath.New("search"), lineSearch(true, 0, "USD", 0, "7d", true, "3d", 3)),
				},
			},
			{
				Config:           written,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			},
			{
				ResourceName:      "spotlight_line.delivery",
				ImportState:       true,
				ImportStateId:     acctest.ImportID(id, k.Team+"/"+k.Line),
				ImportStateVerify: true,
			},
			{
				Config: tuned,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("spotlight_line.delivery", plancheck.ResourceActionUpdate),
				}},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("spotlight_line.delivery", tfjsonpath.New("search"), lineSearch(true, 120, "EUR", 0, "36h", false, "1d", 3)),
				},
			},
			{
				Config:           tuned,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			},
			{
				ResourceName:      "spotlight_line.delivery",
				ImportState:       true,
				ImportStateId:     acctest.ImportID(id, k.Team+"/"+k.Line),
				ImportStateVerify: true,
			},
			{
				Config:           acctest.ReleasedWorkspace(cp.Workspace) + tunedLine,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{acctest.ExpectForgotten("spotlight_workspace.acc")}},
			},
		},
	})
}
