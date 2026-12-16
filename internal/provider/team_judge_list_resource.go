package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/list/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/usespotlightai/terraform-provider-spotlight/internal/client"
)

var (
	_ list.ListResource              = &TeamJudgeListResource{}
	_ list.ListResourceWithConfigure = &TeamJudgeListResource{}
)

// NewTeamJudgeListResource returns the spotlight_team_judge list resource.
func NewTeamJudgeListResource() list.ListResource {
	return &TeamJudgeListResource{}
}

// TeamJudgeListResource lists the team judges in a workspace.
type TeamJudgeListResource struct {
	client *client.Client
}

// TeamJudgeListResourceModel is the spotlight_team_judge list block's config.
type TeamJudgeListResourceModel struct {
	WorkspaceID types.String `tfsdk:"workspace_id"`
	TeamID      types.String `tfsdk:"team_id"`
}

func (r *TeamJudgeListResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_team_judge"
}

func (r *TeamJudgeListResource) ListResourceConfigSchema(_ context.Context, _ list.ListResourceSchemaRequest, resp *list.ListResourceSchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists the team judges in a workspace, one for each team that has one.",
		Attributes: map[string]schema.Attribute{
			"workspace_id": workspaceIDListAttribute(),
			"team_id":      teamIDListAttribute(),
		},
	}
}

func (r *TeamJudgeListResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientOf(req.ProviderData, &resp.Diagnostics)
}

func (r *TeamJudgeListResource) List(ctx context.Context, req list.ListRequest, stream *list.ListResultsStream) {
	var config TeamJudgeListResourceModel
	diags := req.Config.Get(ctx, &config)
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	judges, err := r.client.ListTeamJudges(ctx, config.WorkspaceID.ValueString())
	if err != nil {
		stream.Results = listFailed("Could not list the team judges", err)
		return
	}

	stream.Results = func(push func(list.ListResult) bool) {
		for _, judge := range limited(ofTeam(judges, config.TeamID.ValueString(), func(each client.TeamJudge) string { return each.TeamID }), req.Limit) {
			if !push(listResult(ctx, req, judge.ID, judge.Address, teamJudgeModel(judge, nil))) {
				return
			}
		}
	}
}
