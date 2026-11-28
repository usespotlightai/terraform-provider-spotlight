resource "random_password" "hook" {
  length  = 32
  special = false
}

# Each time an agent searches Grafana, tell the team in Slack and record an audit trail.
resource "spotlight_hook" "grafana_reads" {
  team_id = spotlight_team.core.id
  key     = "grafana-reads"
  on      = "tool.used"
  match = {
    # If the integration renames or removes the tool, the plan fails here.
    tools = [spotlight_integration.grafana.tools["search"]]
  }
  # when is bare CEL. The plan type-checks it.
  when = "event.inputs.query != ''"
  steps = [
    {
      name = "notify"
      call = spotlight_integration.slack.tools["post-message"]
      with = {
        channel = "C024BE91L"
        # Terraform does not interpolate an expression in $${{ }}. The plan type-checks it.
        text = "Agent searched Grafana: $${{ event.inputs.query }}"
      }
    },
    {
      name = "audit"
      request = {
        url = aws_lambda_function_url.audit.function_url
      }
    },
  ]
  signing = {
    secret_wo         = "whsec_${base64encode(random_password.hook.result)}"
    secret_wo_version = 1
  }
}

# Block a pull request that changes the migrations until the endpoint of a DBA lets it open.
resource "spotlight_hook" "migrations" {
  team_id = spotlight_team.core.id
  key     = "migrations-need-a-dba"
  on      = "pull-request.opening"
  match = {
    paths = ["db/migrations/**"]
  }
  vars = { migrations = "db/migrations/" }
  steps = [
    {
      name = "review"
      request = {
        url  = "https://dba.acme.dev/review"
        body = "$${{ {'pr': event.title, 'files': event.changed.filter(path, path.startsWith(vars.migrations))} }}"
      }
    },
  ]
  signing = {
    oidc = { audience = "https://dba.acme.dev" }
  }
  failure         = "block"
  timeout_seconds = 20
}

# Before a run at the ci-fix station starts, have a fast model pull the failing
# test out of the check log, and add it to the run's briefing.
resource "spotlight_hook" "ci_context" {
  team_id = spotlight_team.core.id
  key     = "ci-context"
  on      = "run.starting"
  match = {
    stations = ["ci-fix"]
  }
  steps = [
    {
      name = "log"
      call = spotlight_integration.ci.tools["check-log"]
      with = { task = "$${{ task.url }}" }
    },
    {
      name = "extract"
      call = spotlight_integration.workersai.tools["extract"]
      with = {
        text   = "$${{ step.log.output }}"
        fields = { test = "The name of the failing test" }
      }
    },
  ]
  # The plan type-checks each expression in brief.
  brief = "The failing test is $${{ step.extract.output.test }}."
}
