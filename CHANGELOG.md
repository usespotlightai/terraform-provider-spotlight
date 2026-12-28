# Changelog

## [0.1.0-rc.17](https://github.com/usespotlightai/terraform-provider-spotlight/compare/v0.1.0-rc.16...v0.1.0-rc.17) (2026-12-28)


### Features

* add spotlight_agent ([#119](https://github.com/usespotlightai/terraform-provider-spotlight/issues/119)) ([6ec7bba](https://github.com/usespotlightai/terraform-provider-spotlight/commit/6ec7bbaa362cae13c7194bc8118560111131f3a2))

## [0.1.0-rc.16](https://github.com/usespotlightai/terraform-provider-spotlight/compare/v0.1.0-rc.15...v0.1.0-rc.16) (2026-12-16)


### Features

* add the spotlight_memories resource, one per memory scope, with a plan-time check and a list resource ([#113](https://github.com/usespotlightai/terraform-provider-spotlight/issues/113)) ([6a89e04](https://github.com/usespotlightai/terraform-provider-spotlight/commit/6a89e04a22de6645579022f98421c527010818d0)), refs [#112](https://github.com/usespotlightai/terraform-provider-spotlight/issues/112)
* add the spotlight_team_judge resource ([#115](https://github.com/usespotlightai/terraform-provider-spotlight/issues/115)) ([0c7d916](https://github.com/usespotlightai/terraform-provider-spotlight/commit/0c7d916dddba2a43ef944b5b27c4c67fc882bcc1))

## [0.1.0-rc.15](https://github.com/usespotlightai/terraform-provider-spotlight/compare/v0.1.0-rc.14...v0.1.0-rc.15) (2026-12-10)


### Features

* **line:** a search or replay_check ceiling left out is sized by Spotlight, not 10 ([#108](https://github.com/usespotlightai/terraform-provider-spotlight/issues/108)) ([6fedca3](https://github.com/usespotlightai/terraform-provider-spotlight/commit/6fedca3cc87320058403d99fe85464be20db262c))
* maintenance is on at every station of a line, without naming a station (R11 F13) ([#105](https://github.com/usespotlightai/terraform-provider-spotlight/issues/105)) ([0782942](https://github.com/usespotlightai/terraform-provider-spotlight/commit/07829427fb4a40ce516522e9c0d146ed7499547c))


### Bug Fixes

* **line:** a canary_monthly_ceiling left out is sized by Spotlight, not four times the search ceiling ([#110](https://github.com/usespotlightai/terraform-provider-spotlight/issues/110)) ([20bdc17](https://github.com/usespotlightai/terraform-provider-spotlight/commit/20bdc17ec3df04a06ecc5bd960274df3788827bb))
* **line:** a replay_check max_regressions left out sends nothing, so Spotlight sizes it to replay noise ([#109](https://github.com/usespotlightai/terraform-provider-spotlight/issues/109)) ([a59d4b9](https://github.com/usespotlightai/terraform-provider-spotlight/commit/a59d4b92383d0d2a24cb4fe11a2a246036b7ccd7))

## [0.1.0-rc.14](https://github.com/usespotlightai/terraform-provider-spotlight/compare/v0.1.0-rc.13...v0.1.0-rc.14) (2026-12-05)


### Features

* add must_hold to the line judge, claims a replay must meet whatever the pass threshold (DOP-66) ([#102](https://github.com/usespotlightai/terraform-provider-spotlight/issues/102)) ([b566693](https://github.com/usespotlightai/terraform-provider-spotlight/commit/b566693f306631157afd12d5f1b5099afee31c7d))
* add search and canary to the maintenance block of spotlight_line ([#96](https://github.com/usespotlightai/terraform-provider-spotlight/issues/96)) ([4fa272c](https://github.com/usespotlightai/terraform-provider-spotlight/commit/4fa272cbe5b860bf042aaad20d12c02c9d35b0cd))
* add the gate, catastrophe and search slot settings to spotlight_line (B6) ([#98](https://github.com/usespotlightai/terraform-provider-spotlight/issues/98)) ([692e0df](https://github.com/usespotlightai/terraform-provider-spotlight/commit/692e0df5d9c19cbf2b52487411796dbbade9112f))
* add working_copies to line, workspace runners, runner pool and runner trust ([#101](https://github.com/usespotlightai/terraform-provider-spotlight/issues/101)) ([5e7ceef](https://github.com/usespotlightai/terraform-provider-spotlight/commit/5e7ceef8401c98855edc6654021982cd2dba0089))
* file maintenance automatically on a new line when maintenance.file is left out (DOP-1) ([#100](https://github.com/usespotlightai/terraform-provider-spotlight/issues/100)) ([0b01602](https://github.com/usespotlightai/terraform-provider-spotlight/commit/0b01602656a9553c7ed2044b032b3b8ec4c84cd6))
* size the line's monthly search ceiling when left out, and add canary_monthly_ceiling (DOP-14) ([#99](https://github.com/usespotlightai/terraform-provider-spotlight/issues/99)) ([399166e](https://github.com/usespotlightai/terraform-provider-spotlight/commit/399166e7a7c536ecd7d19a8478ad31bead1d7576))


### Bug Fixes

* plan no change to an unchanged judge whose state predates must_hold (DOP-68) ([#103](https://github.com/usespotlightai/terraform-provider-spotlight/issues/103)) ([1616587](https://github.com/usespotlightai/terraform-provider-spotlight/commit/16165870a86cd3ff6ddb9f7888af0af96ee925de))

## [0.1.0-rc.13](https://github.com/usespotlightai/terraform-provider-spotlight/compare/v0.1.0-rc.12...v0.1.0-rc.13) (2026-11-29)


### ⚠ BREAKING CHANGES

* judge only replays, and add the maintenance block to spotlight_line ([#94](https://github.com/usespotlightai/terraform-provider-spotlight/issues/94))

### Features

* judge only replays, and add the maintenance block to spotlight_line ([#94](https://github.com/usespotlightai/terraform-provider-spotlight/issues/94)) ([9698ae9](https://github.com/usespotlightai/terraform-provider-spotlight/commit/9698ae9c22f45541c663a4c411982533bc1e16ba))

## [0.1.0-rc.12](https://github.com/usespotlightai/terraform-provider-spotlight/compare/v0.1.0-rc.11...v0.1.0-rc.12) (2026-11-29)


### Features

* add requests_per_day to the search of spotlight_line and its stations ([#89](https://github.com/usespotlightai/terraform-provider-spotlight/issues/89)) ([1665a11](https://github.com/usespotlightai/terraform-provider-spotlight/commit/1665a11097346de2455d56e9869b8ae9a3129981))
* let a hook plan its briefing and look things up before the agent starts ([#92](https://github.com/usespotlightai/terraform-provider-spotlight/issues/92)) ([62ec89a](https://github.com/usespotlightai/terraform-provider-spotlight/commit/62ec89a490eed2f3f8c3a09129b8abc39c517b02))


### Bug Fixes

* name the Spotlight URL when there is no token or the token is refused ([#90](https://github.com/usespotlightai/terraform-provider-spotlight/issues/90)) ([6f798aa](https://github.com/usespotlightai/terraform-provider-spotlight/commit/6f798aae0263b8f30b4ad9c8dd97c99fae97074f))

## [0.1.0-rc.11](https://github.com/usespotlightai/terraform-provider-spotlight/compare/v0.1.0-rc.10...v0.1.0-rc.11) (2026-11-23)


### ⚠ BREAKING CHANGES

* spotlight_inference_endpoint is removed. Remove it from your configuration, and from state with a removed block or terraform state rm.

### Features

* remove spotlight_inference_endpoint ([#86](https://github.com/usespotlightai/terraform-provider-spotlight/issues/86)) ([8170a2d](https://github.com/usespotlightai/terraform-provider-spotlight/commit/8170a2df2eca8903fb77c552e00e6416234a7cc3))

## [0.1.0-rc.10](https://github.com/usespotlightai/terraform-provider-spotlight/compare/v0.1.0-rc.9...v0.1.0-rc.10) (2026-11-21)


### ⚠ BREAKING CHANGES

* drop the secret source, and take value_wo only with value_wo_version ([#78](https://github.com/usespotlightai/terraform-provider-spotlight/issues/78))

### Features

* drop the secret source, and take value_wo only with value_wo_version ([#78](https://github.com/usespotlightai/terraform-provider-spotlight/issues/78)) ([cf0f4d5](https://github.com/usespotlightai/terraform-provider-spotlight/commit/cf0f4d5df42581134eeb8a2209f67bd61284e286))
* let spotlight_harness_profile name workspace secrets that egress injects into its runs ([#80](https://github.com/usespotlightai/terraform-provider-spotlight/issues/80)) ([60b56bf](https://github.com/usespotlightai/terraform-provider-spotlight/commit/60b56bf7823a860316b4bc9de9d44daad24cbc23))
* let spotlight_secret allow its value in a sandbox and spotlight_harness_profile put it in env ([#81](https://github.com/usespotlightai/terraform-provider-spotlight/issues/81)) ([851c076](https://github.com/usespotlightai/terraform-provider-spotlight/commit/851c07672a5dcb128123c0140c4fce230de561a8))


### Bug Fixes

* sync the resource API after the plan tiers removal, and send empty secrets and env in the export test ([#85](https://github.com/usespotlightai/terraform-provider-spotlight/issues/85)) ([e91c9c5](https://github.com/usespotlightai/terraform-provider-spotlight/commit/e91c9c5be8d72e89a3a3d6e6316629811b11a0f5))

## [0.1.0-rc.9](https://github.com/usespotlightai/terraform-provider-spotlight/compare/v0.1.0-rc.8...v0.1.0-rc.9) (2026-11-16)


### Features

* add the spotlight_inference_endpoint resource ([#74](https://github.com/usespotlightai/terraform-provider-spotlight/issues/74)) ([bc1bf7b](https://github.com/usespotlightai/terraform-provider-spotlight/commit/bc1bf7bb2017e2ad32b4f95cd06da90fc31126b9))

## [0.1.0-rc.8](https://github.com/usespotlightai/terraform-provider-spotlight/compare/v0.1.0-rc.7...v0.1.0-rc.8) (2026-11-15)


### Features

* judge a station by claims and a pass threshold, and send the commit that wrote them ([#75](https://github.com/usespotlightai/terraform-provider-spotlight/issues/75)) ([07313de](https://github.com/usespotlightai/terraform-provider-spotlight/commit/07313de98fe552f3c61a3e1546b4503ee0e4f320))
* set the member a line assigns tasks to with default_assignee ([#72](https://github.com/usespotlightai/terraform-provider-spotlight/issues/72)) ([ae7971b](https://github.com/usespotlightai/terraform-provider-spotlight/commit/ae7971b66f4a3b18db80480dceb5c2d1f6eae246))

## [0.1.0-rc.7](https://github.com/usespotlightai/terraform-provider-spotlight/compare/v0.1.0-rc.6...v0.1.0-rc.7) (2026-11-13)


### Features

* use the address of the one spotlight login when no url is set ([#69](https://github.com/usespotlightai/terraform-provider-spotlight/issues/69)) ([00c60bb](https://github.com/usespotlightai/terraform-provider-spotlight/commit/00c60bba759931ca57191622262df52a5249f93c))

## [0.1.0-rc.6](https://github.com/usespotlightai/terraform-provider-spotlight/compare/v0.1.0-rc.5...v0.1.0-rc.6) (2026-11-08)


### Features

* add warm_sandboxes to spotlight_line ([#67](https://github.com/usespotlightai/terraform-provider-spotlight/issues/67)) ([c1df884](https://github.com/usespotlightai/terraform-provider-spotlight/commit/c1df884c6cf5f555c974ca81d4c179b6a5d1f634))

## [0.1.0-rc.5](https://github.com/usespotlightai/terraform-provider-spotlight/compare/v0.1.0-rc.4...v0.1.0-rc.5) (2026-11-01)


### Features

* add outbound_hosts to spotlight_workspace ([#65](https://github.com/usespotlightai/terraform-provider-spotlight/issues/65)) ([f6d9961](https://github.com/usespotlightai/terraform-provider-spotlight/commit/f6d99616cc8ce10e11ed5c3fd32c7f95a1b1dc5f))

## [0.1.0-rc.4](https://github.com/usespotlightai/terraform-provider-spotlight/compare/v0.1.0-rc.3...v0.1.0-rc.4) (2026-11-01)


### ⚠ BREAKING CHANGES

* call the control plane's versioned /api/v1 resource API ([#63](https://github.com/usespotlightai/terraform-provider-spotlight/issues/63))

### Features

* call the control plane's versioned /api/v1 resource API ([#63](https://github.com/usespotlightai/terraform-provider-spotlight/issues/63)) ([2b1e05c](https://github.com/usespotlightai/terraform-provider-spotlight/commit/2b1e05ce076b4999d0d9d1e6eabbdb210c6ba2d7))
* **SPO-232:** Add the search block to spotlight_line ([#60](https://github.com/usespotlightai/terraform-provider-spotlight/issues/60)) ([b4befbd](https://github.com/usespotlightai/terraform-provider-spotlight/commit/b4befbd1e80eb3744157528516b6f39aed9e65f2))


### Bug Fixes

* Accept a check and a setup of many lines, and refuse one longer than 65536 characters at plan ([#58](https://github.com/usespotlightai/terraform-provider-spotlight/issues/58)) ([c9c3ac8](https://github.com/usespotlightai/terraform-provider-spotlight/commit/c9c3ac8aa3131cdbfa9a10bffaae256b01cac2c3))

## [0.1.0-rc.3](https://github.com/usespotlightai/terraform-provider-spotlight/compare/v0.1.0-rc.2...v0.1.0-rc.3) (2026-10-22)


### ⚠ BREAKING CHANGES

* Rename spotlight_workspace_token_trust to spotlight_oidc_trust ([#55](https://github.com/usespotlightai/terraform-provider-spotlight/issues/55))

### Features

* Rename spotlight_workspace_token_trust to spotlight_oidc_trust ([#55](https://github.com/usespotlightai/terraform-provider-spotlight/issues/55)) ([c227dfd](https://github.com/usespotlightai/terraform-provider-spotlight/commit/c227dfd0a1813e329a80c48dc89f56efd0474bd4))
* Use the login from spotlight login when no token or OIDC trust is set ([#54](https://github.com/usespotlightai/terraform-provider-spotlight/issues/54)) ([b09d3a8](https://github.com/usespotlightai/terraform-provider-spotlight/commit/b09d3a89cb8c79a97142ef776737e9e50e93653a))

## [0.1.0-rc.2](https://github.com/usespotlightai/terraform-provider-spotlight/compare/v0.1.0-rc.1...v0.1.0-rc.2) (2026-10-19)


### Bug Fixes

* **SPO-212:** Bring the SPO-220 to SPO-230 vocabulary renames to main, and match the API's create-workspaces permission ([#51](https://github.com/usespotlightai/terraform-provider-spotlight/issues/51)) ([4e7fe9c](https://github.com/usespotlightai/terraform-provider-spotlight/commit/4e7fe9cc8dd6588f5b6aa6e3fa67c37d3469691d))
