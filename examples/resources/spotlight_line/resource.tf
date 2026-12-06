resource "spotlight_line" "core_delivery" {
  team_id          = spotlight_team.core.id
  key              = "delivery"
  name             = "Delivery"
  role             = "delivery"
  runners          = ["vpc-internal"]
  warm_sandboxes   = 2
  default_assignee = "ada@example.com"

  working_copies = {
    store = "pando-eu"
  }

  repository {
    name  = "acme/api"
    image = "ghcr.io/acme/api-runner:main"
    setup = "npm ci"
  }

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
    profile   = "careful"
    prompt    = file("${path.module}/prompts/core/delivery/implementation.md")
    check     = "npm test"
    tools     = ["linear.comment"]
    skills    = ["grafana"]
    runners   = ["gpu"]
    passes_to = ["code-review"]

    judge {
      claims = [
        "The change touches only the files the task names.",
        "Every new function has a test.",
        "The change adds a CHANGELOG entry.",
      ]
      pass_threshold = 0.5
      must_hold      = ["The change adds a CHANGELOG entry."]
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
    harness   = "claude-code"
    prompt    = "Review the change."
    tools     = ["pull-request"]
    passes_to = ["implementation"]
    ends      = true
  }

  station {
    key  = "completed"
    name = "Completed"
    kind = "completed"
  }

  reaction {
    happening = "github.checks.failed"
    from      = "implementation"
    to        = "implementation"
  }

  maintenance {
    station  = "implementation"
    max_open = 2
    file     = "ask"
    search   = "automatic"

    canary {
      share   = 0.3
      window  = "14d"
      on_pass = "suggest"
    }
  }

  replay_check {
    max_regressions = 0
    ceiling         = 10
    currency        = "USD"
    min_gain        = 0.05
  }

  search {
    monthly_ceiling  = 100
    currency         = "USD"
    ceiling          = 10
    period           = "7d"
    on_alert         = true
    cooldown         = "3d"
    requests_per_day = 3
  }

  source {
    repository = "acme/platform"
    path       = "teams/core/delivery.tf"
  }
}
