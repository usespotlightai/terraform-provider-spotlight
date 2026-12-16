# A judge runs no tools, so its profile carries no MCP servers, secrets or native tool settings.
resource "spotlight_harness_profile" "core_judge" {
  team_id = spotlight_team.core.id
  key     = "judge"
}

resource "spotlight_team_judge" "core" {
  team_id = spotlight_team.core.id
  harness = "claude-code"
  profile = spotlight_harness_profile.core_judge.key
  model   = "claude-opus-5-5"
  effort  = "medium"
}
