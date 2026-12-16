resource "spotlight_team_judge" "core" {
  team_id = spotlight_team.core.id
  harness = "claude-code"
  profile = spotlight_harness_profile.core_careful.key
  model   = "claude-opus-5-5"
  effort  = "high"
}
