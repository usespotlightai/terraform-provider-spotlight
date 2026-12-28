terraform {
  required_providers {
    spotlight = {
      source = "usespotlightai/spotlight"
    }
  }
}

import {
  to = spotlight_workspace.acme
  id = "acme"
}

resource "spotlight_workspace" "acme" {
  name           = "Acme"
  slug           = "acme"
  outbound_hosts = ["*.acme.io", "api.example.com"]
}

import {
  to = spotlight_secret.linear_api_key
  id = "00000000-0000-4000-8000-00000000a0a0/LINEAR_API_KEY"
}

resource "spotlight_secret" "linear_api_key" {
  workspace_id = spotlight_workspace.acme.id
  name         = "LINEAR_API_KEY"
  bindings = [
    {
      host     = "api.linear.app"
      location = "header"
      name     = "authorization"
      prefix   = "Bearer "
    },
  ]
  value_wo         = var.secret_linear_api_key
  value_wo_version = 1
}

import {
  to = spotlight_secret.linear_signing
  id = "00000000-0000-4000-8000-00000000a0a0/LINEAR_SIGNING"
}

resource "spotlight_secret" "linear_signing" {
  workspace_id = spotlight_workspace.acme.id
  name         = "LINEAR_SIGNING"
  bindings     = []
}

import {
  to = spotlight_secret.dev_github_app_key
  id = "00000000-0000-4000-8000-00000000a0a0/DEV_GITHUB_APP_KEY"
}

resource "spotlight_secret" "dev_github_app_key" {
  workspace_id = spotlight_workspace.acme.id
  name         = "DEV_GITHUB_APP_KEY"
  bindings     = []
  sandbox      = "env"
}

import {
  to = spotlight_oidc_trust.github-main
  id = "00000000-0000-4000-8000-00000000a0a0/github-main"
}

resource "spotlight_oidc_trust" "github-main" {
  workspace_id     = spotlight_workspace.acme.id
  key              = "github-main"
  issuer           = "https://token.actions.githubusercontent.com"
  audience         = "spotlight"
  subject          = "repo:acme/platform:ref:refs/heads/main"
  scopes           = ["configure", "secrets"]
  lifetime_minutes = 15
}

import {
  to = spotlight_oidc_trust.github-pull-requests
  id = "00000000-0000-4000-8000-00000000a0a0/github-pull-requests"
}

resource "spotlight_oidc_trust" "github-pull-requests" {
  workspace_id = spotlight_workspace.acme.id
  key          = "github-pull-requests"
  issuer       = "https://token.actions.githubusercontent.com"
  audience     = "spotlight"
  subject      = "repo:acme/platform:pull_request"
  claims = {
    repository_owner = "acme"
  }
  scopes           = ["plan"]
  lifetime_minutes = 10
}

import {
  to = spotlight_runner_trust.production-cluster
  id = "00000000-0000-4000-8000-00000000a0a0/production-cluster"
}

resource "spotlight_runner_trust" "production-cluster" {
  workspace_id = spotlight_workspace.acme.id
  key          = "production-cluster"
  issuer       = "https://oidc.eks.eu-west-1.amazonaws.com/id/EXAMPLE"
  subject      = "system:serviceaccount:spotlight:runner"
  audience     = "spotlight"
  labels       = ["gpu"]
  working_copies = {
    store = "s3://acme/working-copies"
  }
}

import {
  to = spotlight_egress.shared
  id = "00000000-0000-4000-8000-00000000a0a0/shared"
}

resource "spotlight_egress" "shared" {
  workspace_id  = spotlight_workspace.acme.id
  key           = "shared"
  url           = "https://egress.acme.dev"
  token         = var.egress_shared_token
  token_version = 2
}

import {
  to = spotlight_runner_pool.burst
  id = "00000000-0000-4000-8000-00000000a0a0/burst"
}

resource "spotlight_runner_pool" "burst" {
  workspace_id  = spotlight_workspace.acme.id
  key           = "burst"
  labels        = ["vpc-internal"]
  max_runs      = 4
  token         = var.runner_pool_burst_token
  token_version = 2
  working_copies = {
    store = "s3://acme/working-copies"
    base  = "base-v1"
  }
}

import {
  to = spotlight_runner_pool.k8s-jobs
  id = "00000000-0000-4000-8000-00000000a0a0/k8s-jobs"
}

resource "spotlight_runner_pool" "k8s-jobs" {
  workspace_id = spotlight_workspace.acme.id
  key          = "k8s-jobs"
  labels       = []
  provision = {
    url            = "https://provisioner.acme.dev/runs"
    secret         = var.runner_pool_k8s-jobs_provision_secret
    secret_version = 1
    egress         = spotlight_egress.shared.id
  }
}

import {
  to = spotlight_workspace_runners.acme
  id = "00000000-0000-4000-8000-00000000a0a0/acme"
}

resource "spotlight_workspace_runners" "acme" {
  workspace_id = spotlight_workspace.acme.id
  trusts       = [spotlight_runner_trust.production-cluster.key]
  pools        = [spotlight_runner_pool.burst.key, spotlight_runner_pool.k8s-jobs.key]
  working_copies = {
    store = "s3://acme/working-copies"
  }
}

import {
  to = spotlight_team.core
  id = "00000000-0000-4000-8000-00000000a0a0/core"
}

resource "spotlight_team" "core" {
  workspace_id = spotlight_workspace.acme.id
  key          = "core"
  name         = "Core"
}

import {
  to = spotlight_line.core_delivery
  id = "00000000-0000-4000-8000-00000000a0a0/core/delivery"
}

resource "spotlight_line" "core_delivery" {
  team_id = spotlight_team.core.id
  key     = "delivery"
  name    = "Delivery"
  role    = "review"
  runners = ["vpc-internal"]
  working_copies = {
    store = "s3://acme/working-copies"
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
    profile   = spotlight_harness_profile.core_careful.key
    prompt    = file("${path.module}/prompts/core/delivery/implementation.md")
    check     = "npm test"
    diffs     = true
    decisions = true
    memories  = false
    tools     = ["${spotlight_integration.core_linear.integration}.comment", "pull-request"]
    skills    = [spotlight_skill.core_grafana.key]
    runners   = ["gpu"]
    passes_to = ["code-review"]
    ends      = false

    judge {
      claims = [
        "The change touches only the files the task names.",
        "Every new function has a test.",
      ]
      pass_threshold = 1
    }

    alert {
      measure  = "sent_back_rate"
      rises_by = 0.2
      over     = 20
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
      ceiling          = 20
      cooldown         = "12h"
      iterations       = 4
      objective        = "cost"
      requests_per_day = 5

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
    harness   = "claude-code"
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
    enabled          = true
    monthly_ceiling  = 100
    currency         = "USD"
    ceiling          = 10
    period           = "7d"
    on_alert         = false
    cooldown         = "3d"
    requests_per_day = 4
  }

  source {
    repository = "acme/platform"
    path       = "teams/core/delivery.tf"
  }
}

import {
  to = spotlight_skill.core_grafana
  id = "00000000-0000-4000-8000-00000000a0a0/core/grafana"
}

resource "spotlight_skill" "core_grafana" {
  team_id = spotlight_team.core.id
  key     = "grafana"
  files = {
    "SKILL.md"               = file("${path.module}/skills/core/grafana/SKILL.md")
    "queries/latency.promql" = file("${path.module}/skills/core/grafana/queries/latency.promql")
  }
}

import {
  to = spotlight_integration.core_linear
  id = "00000000-0000-4000-8000-00000000a0a0/core/linear"
}

resource "spotlight_integration" "core_linear" {
  team_id = spotlight_team.core.id
  definition = {
    actions = {
      comment = {
        request = {
          auth = {
            secrets = ["secret.${spotlight_secret.linear_api_key.name}"]
          }
          body = {
            query = "$${{ inputs.body }}"
          }
          headers = {
            Content-Type = "application/json"
          }
          method = "POST"
          url    = "https://api.linear.app/graphql"
        }
      }
    }
    integration = "linear"
    tools = {
      comment = {
        description = "Comment on the issue.\n"
        action      = "comment"
        inputs = {
          body = {
            required = true
            type     = "string"
          }
        }
      }
    }
  }
}

import {
  to = spotlight_hook.core_linear-comments
  id = "00000000-0000-4000-8000-00000000a0a0/core/linear-comments"
}

resource "spotlight_hook" "core_linear-comments" {
  team_id = spotlight_team.core.id
  key     = "linear-comments"
  on      = "tool.using"
  match = {
    tools    = [spotlight_integration.core_linear.tools["comment"]]
    stations = ["implementation"]
  }
  when = "event.inputs.body != ''"
  vars = {
    channel = "C024BE91L"
  }
  signing = {
    secret_wo         = var.hook_core_linear-comments_signing_secret
    secret_wo_version = 2
  }
  failure         = "block"
  timeout_seconds = 20
  steps = [
    {
      name = "notify"
      call = spotlight_integration.core_linear.tools["comment"]
      with = {
        body = "Agent commented: $${{ event.inputs.body }}"
      }
    },
    {
      name = "audit"
      request = {
        url = "https://audit.acme.dev/events"
        headers = {
          x-team = "core"
        }
        body = {
          tool = "$${{ event.tool }}"
        }
        from = "network"
      }
    },
  ]
}

import {
  to = spotlight_hook.core_merged
  id = "00000000-0000-4000-8000-00000000a0a0/core/merged"
}

resource "spotlight_hook" "core_merged" {
  team_id = spotlight_team.core.id
  key     = "merged"
  on      = "pull-request.merged"
  signing = {
    oidc = {
      audience = "https://dba.acme.dev"
    }
  }
  steps = [
    {
      name = "review"
      request = {
        url = "https://dba.acme.dev/review"
      }
    },
    {
      name = "tell"
      call = spotlight_integration.core_linear.tools["comment"]
    },
  ]
}

import {
  to = spotlight_harness_profile.core_careful
  id = "00000000-0000-4000-8000-00000000a0a0/core/careful"
}

resource "spotlight_harness_profile" "core_careful" {
  team_id = spotlight_team.core.id
  key     = "careful"
  permissions = {
    allow = ["read", "execute(npm test *)"]
    ask   = []
    deny  = ["read(.env)"]
  }
  mcp_servers = [
    {
      args    = ["-y", "linear-mcp"]
      command = "npx"
      env = {
        LINEAR_WORKSPACE = "acme"
      }
      name = "linear"
    },
  ]
  native = {
    claude-code = {
      includeCoAuthoredBy = false
    }
    codex = "model_verbosity = \"low\"\n"
  }
  secrets = [spotlight_secret.linear_signing.name]
  env = {
    GITHUB_APP_PRIVATE_KEY = spotlight_secret.dev_github_app_key.name
  }
}

import {
  to = spotlight_agent.core_juno
  id = "00000000-0000-4000-8000-00000000a0a0/core/juno"
}

resource "spotlight_agent" "core_juno" {
  team_id         = spotlight_team.core.id
  key             = "juno"
  name            = "Juno"
  role            = "Fixes flaky tests"
  prompt          = file("${path.module}/agents/core/juno.md")
  harness         = "claude-code"
  effort          = "high"
  repositories    = ["acme/api"]
  tools           = [spotlight_integration.core_linear.integration, "${spotlight_integration.core_linear.integration}.comment", "sentry"]
  monthly_ceiling = 50

  avatar {
    shape = "clover"
    color = "teal"
  }

  tasks {
    lines    = [spotlight_line.core_delivery.key]
    file     = "propose"
    max_open = 3
  }

  routine {
    key         = "morning"
    cron        = "0 9 * * 1-5"
    timezone    = "Europe/Luxembourg"
    instruction = "Report the flaky tests of yesterday."
  }

  routine {
    key = "red-main"
    on  = "github.checks.failed"
    match = {
      branch = "main"
    }
    instruction = "Find the change that broke it."
  }
}
