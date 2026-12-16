package provider_test

import (
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/usespotlightai/terraform-provider-spotlight/internal/acctest"
	"github.com/usespotlightai/terraform-provider-spotlight/internal/client"
	"github.com/usespotlightai/terraform-provider-spotlight/internal/fakeapi"
)

func seededTeamJudges(t *testing.T, seeded acctest.Seeded) (core, platform acctest.Listed) {
	t.Helper()

	set := func(team client.Team, profile string) acctest.Listed {
		t.Helper()

		_, err := seeded.Client.CreateHarnessProfile(t.Context(), team.ID, client.HarnessProfileInput{Key: profile})
		acctest.Must(t, err)
		judge, err := seeded.Client.CreateTeamJudge(t.Context(), team.ID, client.TeamJudgeInput{Harness: "claude-code", Profile: profile, Model: "claude-opus-5-5", Effort: "high"})
		acctest.Must(t, err)

		return acctest.ListedAs(judge.Meta)
	}

	set(seeded.OtherCore, "careful")

	return set(seeded.Core, "careful"), set(seeded.Platform, "thorough")
}

func TestTeamJudgeListResource(t *testing.T) {
	fake := fakeapi.New(t)
	seeded := acctest.Seed(t, fake)
	core, platform := seededTeamJudges(t, seeded)

	all := acctest.List(t, fake, "spotlight_team_judge", map[string]string{"workspace_id": seeded.Workspace.ID})
	if want := []acctest.Listed{core, platform}; !slices.Equal(all, want) {
		t.Errorf("listed %v, want %v", all, want)
	}

	inCore := acctest.List(t, fake, "spotlight_team_judge", map[string]string{"workspace_id": seeded.Workspace.ID, "team_id": seeded.Core.ID})
	if want := []acctest.Listed{core}; !slices.Equal(inCore, want) {
		t.Errorf("listed %v in the core team, want %v", inCore, want)
	}
}

func TestTeamJudgeListResourceQuery(t *testing.T) {
	fake := fakeapi.New(t)
	seeded := acctest.Seed(t, fake)
	core, platform := seededTeamJudges(t, seeded)

	resource.UnitTest(t, resource.TestCase{
		TerraformVersionChecks:   acctest.Query,
		ProtoV6ProviderFactories: acctest.FakeProviderFactories(fake),
		Steps: []resource.TestStep{
			{Config: acctest.SeededConfig},
			{
				Query: true,
				Config: acctest.QueryConfig(
					acctest.ListBlock("spotlight_team_judge", "all", map[string]string{"workspace_id": seeded.Workspace.ID}),
					acctest.ListBlock("spotlight_team_judge", "core", map[string]string{"workspace_id": seeded.Workspace.ID, "team_id": seeded.Core.ID}),
				),
				QueryResultChecks: slices.Concat(
					acctest.ExpectListed("spotlight_team_judge.all", core, platform),
					acctest.ExpectListed("spotlight_team_judge.core", core),
				),
			},
		},
	})
}
