package provider_test

import (
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/usespotlightai/terraform-provider-spotlight/internal/acctest"
	"github.com/usespotlightai/terraform-provider-spotlight/internal/client"
	"github.com/usespotlightai/terraform-provider-spotlight/internal/fakeapi"
)

func seededMemorySets(t *testing.T, seeded acctest.Seeded) (core, coreDelivery, platform acctest.Listed) {
	t.Helper()

	create := func(team client.Team, line *string) acctest.Listed {
		t.Helper()

		created, err := seeded.Client.CreateMemorySet(t.Context(), team.ID, client.MemorySetInput{
			Line:  line,
			Files: map[string]string{"upload-retries": "Uploads retry in the request, not from a queue.\n"},
		})
		acctest.Must(t, err)

		return acctest.ListedAs(created.Meta)
	}

	delivery := "delivery"
	create(seeded.OtherCore, nil)

	return create(seeded.Core, nil), create(seeded.Core, &delivery), create(seeded.Platform, nil)
}

func TestMemoriesListResource(t *testing.T) {
	fake := fakeapi.New(t)
	seeded := acctest.Seed(t, fake)
	core, coreDelivery, platform := seededMemorySets(t, seeded)

	all := acctest.List(t, fake, "spotlight_memories", map[string]string{"workspace_id": seeded.Workspace.ID})
	if want := []acctest.Listed{core, coreDelivery, platform}; !slices.Equal(all, want) {
		t.Errorf("listed %v, want %v", all, want)
	}

	inCore := acctest.List(t, fake, "spotlight_memories", map[string]string{"workspace_id": seeded.Workspace.ID, "team_id": seeded.Core.ID})
	if want := []acctest.Listed{core, coreDelivery}; !slices.Equal(inCore, want) {
		t.Errorf("listed %v in the core team, want %v", inCore, want)
	}
}

func TestMemoriesListResourceQuery(t *testing.T) {
	fake := fakeapi.New(t)
	seeded := acctest.Seed(t, fake)
	core, coreDelivery, platform := seededMemorySets(t, seeded)

	resource.UnitTest(t, resource.TestCase{
		TerraformVersionChecks:   acctest.Query,
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{Config: acctest.SeededConfig},
			{
				Query: true,
				Config: acctest.QueryConfig(
					acctest.ListBlock("spotlight_memories", "all", map[string]string{"workspace_id": seeded.Workspace.ID}),
					acctest.ListBlock("spotlight_memories", "core", map[string]string{"workspace_id": seeded.Workspace.ID, "team_id": seeded.Core.ID}),
				),
				QueryResultChecks: slices.Concat(
					acctest.ExpectListed("spotlight_memories.all", core, coreDelivery, platform),
					acctest.ExpectListed("spotlight_memories.core", core, coreDelivery),
				),
			},
		},
	})
}
