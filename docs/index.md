---
page_title: "Spotlight Provider"
description: |-
  Configure a Spotlight workspace as code: its teams, lines, skills, memories, integrations, harness profiles and agents, its secrets, and its runner pools, egresses and trusts.
---

# Spotlight Provider

Configure a [Spotlight](https://github.com/usespotlightai) workspace as code: its teams, the lines their tasks move along, the skills, memories and harness profiles their agents are given, the integrations that connect them to other tools, the named agents that work in its chats, the secrets that Spotlight injects into the requests of those integrations, and the runner pools, egresses and trusts the work runs through.

`terraform query -generate-config-out=generated.tf` gives you a workspace you already have as configuration for this provider, with an `import` block for each resource (see [Reading and listing](#reading-and-listing)). A first `terraform apply` adopts what is there and plans no change, except that it takes over the agents that were added in the app.

## Authentication

The provider calls the Spotlight control plane with a token, sent as `Authorization: Bearer <token>`, which it gets in one of three ways. It uses your login only when no stored API token and no OIDC trust is set.

**On your machine, as you.** Sign in once with the `spotlight` CLI:

```shell
spotlight login
```

Then `terraform plan` works with no token and no environment variables:

```terraform
provider "spotlight" {}
```

The provider reads the login that `spotlight login` keeps in `~/.config/spotlight/credentials.json` (in `$XDG_CONFIG_HOME/spotlight` when `XDG_CONFIG_HOME` is set, and in `$SPOTLIGHT_CONFIG_DIR` when that is set). It uses the login for `url`, or for `SPOTLIGHT_URL`. When neither is set, it uses your one login and its address. When you are signed in to more than one address, set `url` or `SPOTLIGHT_URL` to say which one.

A login acts as you, with your role in the workspace. Runner pools, secrets and trusts need a workspace admin. When your login expires or is revoked, run `spotlight login --url <address>` again. A login is for a person at a terminal; in CI, use `oidc`.

**A stored API token.** Create one in the web app and give it to the provider through the environment:

```shell
export SPOTLIGHT_URL=https://spotlight.example.com
export SPOTLIGHT_API_TOKEN=<token>
```

or through the provider block, as below. Keep the token out of version control.

**From CI, with no stored token.** A `spotlight_oidc_trust` admits the OIDC tokens a CI platform issues its jobs, and the provider exchanges the job's token for a short-lived one with the trust's scopes, exchanging again before it expires. In GitHub Actions, a job granted `permissions: id-token: write` needs only the trust's id:

```shell
export SPOTLIGHT_URL=https://spotlight.example.com
export SPOTLIGHT_OIDC_TRUST=<trust id>
```

or `oidc { trust = "<trust id>" }` in the provider block. On other platforms, give the job's OIDC token in `SPOTLIGHT_OIDC_TOKEN` too. [GitHub Actions without a stored token](guides/github-actions-without-a-stored-token) sets up a pipeline that plans pull requests and applies `main` this way. A stored token and a trust are never used together.

A workspace token, stored or minted, acts only inside the workspace it was created in, and only as its scopes allow. `read`, `plan` and `configure` are a ladder, each allowing what the one before it does: `read` refreshes and imports, `plan` also checks expressions, and `configure` also creates, updates and deletes configuration. Three grants go beside them:

| Scope | Lets the token write |
| --- | --- |
| `configure` | the workspace, teams, lines, skills, memories, integrations, harness profiles, team judges and agents |
| `secrets` | `spotlight_secret` |
| `runners` | `spotlight_runner_pool`, `spotlight_egress`, `spotlight_runner_trust` and `spotlight_workspace_runners` |
| `trusts` | `spotlight_oidc_trust` |

**One token granted `configure`, `secrets`, `runners` and `trusts` manages everything this provider can.** `trusts` decides which CI jobs get tokens and with which scopes, so it is as powerful as all the others together: grant it only to a short-lived token that sets up the trusts, as the guide below does. A token can give a trust only the scopes that it has. A write the token's scopes do not allow fails with `403`, and the provider's diagnostic names the scope the token lacks.

## Workspaces are adopted, not created

A workspace is created by a person signing up in the web app. Terraform adopts it with an `import` block that names its slug, then manages everything inside it:

```terraform
import {
  to = spotlight_workspace.acme
  id = "acme"
}

resource "spotlight_workspace" "acme" {
  name = "Acme"
  slug = "acme"
}
```

A token may not create a workspace, so creating a `spotlight_workspace` with one fails and says to import it instead.

## Reading and listing

The `spotlight_workspace` and `spotlight_team` data sources read a workspace by its slug and a team by its key, for configuration that works inside them without managing them.

Every resource is also a list resource. In Terraform 1.14 and later, a `list` block in a `.tfquery.hcl` file lists the resources in a workspace, and `terraform query -generate-config-out=generated.tf` writes a resource and an `import` block for each, with prompts and skills written inline. Every resource has a resource identity, its `id`, so each can also be imported with an `import` block that names its `identity` (Terraform 1.12 and later).

## Where work runs

Every run gets a fresh runner of its own that ends with it, and only a runner pool or a runner trust lets a machine take work. A `spotlight_runner_pool` without `provision` is pulled from by `spotlight-host`, installed on any machine with the pool's token:

```shell
curl -fsSL https://spotlight.example.com/api/install.sh | SPOTLIGHT_URL=https://spotlight.example.com SPOTLIGHT_TOKEN=<pool token> sh
```

The host claims each run with that token and starts a fresh sandbox for it. A host on a platform that issues its workloads tokens, as Kubernetes does, claims through a `spotlight_runner_trust` instead and has no Spotlight token: set `SPOTLIGHT_TRUST` to the trust's `id` and `SPOTLIGHT_OIDC_TOKEN_FILE` to the path of the projected token. A pool with `provision` is pushed to instead: Spotlight calls its URL for each run, handing a one-run runner its credential. The runners of a push pool send their traffic through the egress that `provision.egress` names: `spotlight` for the egress that Spotlight operates, or the `id` of a `spotlight_egress` that you operate. The egress adds the secrets of each run to the requests that go to their bound hosts. A bound host is a host that a secret of the run is bound to. A host is live state, shown on the web app's Runners page, and never a Terraform resource. A line or station names in `runners` the labels of a pool or trust to place its work. A line's `repository` may name the runner `image` its work runs in, built `FROM ghcr.io/usespotlightai/spotlight-runner`; a host serves it when its `SPOTLIGHT_RUNNER_IMAGE` admits it.

## The commit behind a line

In a GitHub Actions job on github.com, the provider names the commit the job runs on each time it creates or updates a line. It reads `GITHUB_REPOSITORY`, `GITHUB_SHA` and `GITHUB_SERVER_URL`, which GitHub Actions sets in every job, and sends them as the `Spotlight-Source-Commit` header, as in `acme/spotlight-config@3f1c9a7e…`. The first commit that writes a station's claims is kept with that claims version. Insights then links the version to the pull request that merged the commit, or to the commit when no pull request has it. Outside GitHub Actions, or on GitHub Enterprise Server, the provider sends no commit. The header changes no plan and no state.

## Plans check expressions

Integrations contain CEL expressions, written `$${{ ... }}` in HCL so Terraform leaves them alone. `terraform plan` sends each one to the control plane to be type-checked where it is written, so a misspelt field fails the plan with the attribute that contains it named, rather than failing the apply.

## Values Terraform never keeps

A secret's value (`value_wo`), a pull pool's token (`token`), a push pool's signing secret (`provision.secret`) and an egress's token (`token`) are write-only attributes: they are sent to Spotlight and never stored in the plan or the state, so they need Terraform 1.11 or later. Terraform cannot see a change to a value it never keeps, so each has a version beside it (`value_wo_version`, `token_version`, `provision.secret_version`): change it to send the value again. A pull pool or an egress created without a token is issued one by Spotlight, answered only once; the provider does not keep it, and warns that it cannot be used until it is given a token that you have. A pool token or an egress token is given once, ever: rotating it, or deleting or replacing its pool or egress, spends it for good, so a new `token_version` or a replaced pool or egress needs a fresh value, such as a new `random_password`.

## Example Usage

```terraform
terraform {
  required_providers {
    spotlight = {
      source = "usespotlightai/spotlight"
    }
  }
}

# If you do not set url and token, the provider uses SPOTLIGHT_URL and
# SPOTLIGHT_API_TOKEN. With no token, it uses the login that spotlight login
# keeps for url. With no url either, it uses the one login there is.
provider "spotlight" {
  url   = "https://spotlight.example.com"
  token = var.spotlight_token
}

variable "spotlight_token" {
  type      = string
  sensitive = true
}
```

<!-- schema generated by tfplugindocs -->
## Schema

### Optional

- `oidc` (Block, Optional) Authenticate from CI with no stored token: the OIDC token the CI platform issues the job is exchanged, through a `spotlight_oidc_trust`, for a short-lived token, renewed before it expires. In GitHub Actions, a job granted `permissions: id-token: write` needs only `trust`; elsewhere, set the platform's OIDC token as `token`. (see [below for nested schema](#nestedblock--oidc))
- `token` (String, Sensitive) A Spotlight API token. Defaults to `SPOTLIGHT_API_TOKEN`. Leave it unset to authenticate through `oidc`, or as the person who ran `spotlight login`.
- `url` (String) The control plane's URL, as in `https://spotlight.example.com`. Defaults to `SPOTLIGHT_URL`, which the `spotlight` CLI reads too. With neither, and with no token or OIDC trust, it is the address of the one login that `spotlight login` keeps.

<a id="nestedblock--oidc"></a>
### Nested Schema for `oidc`

Optional:

- `audience` (String) The audience to request the OIDC token for, which must be the trust's. Defaults to `SPOTLIGHT_OIDC_AUDIENCE`, then `spotlight`.
- `token` (String, Sensitive) An OIDC token the CI platform issued the job, as GitLab's `id_tokens`, CircleCI's `$CIRCLE_OIDC_TOKEN_V2` or `buildkite-agent oidc request-token` return one. Defaults to `SPOTLIGHT_OIDC_TOKEN`; in GitHub Actions, one is requested for each exchange.
- `trust` (String) The `id` of the OIDC trust to exchange through. Defaults to `SPOTLIGHT_OIDC_TRUST`.
