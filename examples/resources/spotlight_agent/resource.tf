resource "spotlight_agent" "core_juno" {
  team_id         = spotlight_team.core.id
  key             = "juno"
  name            = "Juno"
  role            = "Fixes flaky tests"
  prompt          = file("${path.module}/agents/core/juno.md")
  harness         = "claude-code"
  model           = "claude-opus-5-5"
  effort          = "high"
  repositories    = ["acme/api"]
  monthly_ceiling = 50

  tools = [
    spotlight_integration.core_sentry.integration,
    spotlight_integration.core_linear.tools["comment"],
  ]

  avatar {
    shape = "flower"
    color = "amber"
  }

  tasks {
    lines    = [spotlight_line.core_delivery.key]
    file     = "automatic"
    max_open = 2
  }

  routine {
    key         = "flaky-tests"
    cron        = "0 8 * * 1-5"
    timezone    = "Europe/Luxembourg"
    instruction = "Find the tests that failed and then passed since yesterday. Fix one of them."
  }

  routine {
    key         = "red-main"
    on          = "github.checks.failed"
    match       = { branch = "main" }
    instruction = "Find the change that broke it, and tell its author."
  }
}
