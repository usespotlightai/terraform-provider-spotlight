locals {
  implementation_memories = "memory/core/delivery/implementation"
}

resource "spotlight_memories" "core_delivery_implementation" {
  team_id = spotlight_team.core.id
  line    = spotlight_line.core_delivery.key
  station = "implementation"

  source = {
    repository = "acme/platform"
    path       = local.implementation_memories
  }

  files = {
    for name in fileset("${path.module}/${local.implementation_memories}", "*.md") :
    trimsuffix(name, ".md") => file("${path.module}/${local.implementation_memories}/${name}")
  }
}
