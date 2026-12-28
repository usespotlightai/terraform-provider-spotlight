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
	_ list.ListResource              = &AgentListResource{}
	_ list.ListResourceWithConfigure = &AgentListResource{}
)

// NewAgentListResource returns the spotlight_agent list resource.
func NewAgentListResource() list.ListResource {
	return &AgentListResource{}
}

// AgentListResource lists the agents in a workspace.
type AgentListResource struct {
	client *client.Client
}

// AgentListResourceModel is the spotlight_agent list block's config.
type AgentListResourceModel struct {
	WorkspaceID types.String `tfsdk:"workspace_id"`
	TeamID      types.String `tfsdk:"team_id"`
}

func (r *AgentListResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_agent"
}

func (r *AgentListResource) ListResourceConfigSchema(_ context.Context, _ list.ListResourceSchemaRequest, resp *list.ListResourceSchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists the agents in a workspace.",
		Attributes: map[string]schema.Attribute{
			"workspace_id": workspaceIDListAttribute(),
			"team_id":      teamIDListAttribute(),
		},
	}
}

func (r *AgentListResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientOf(req.ProviderData, &resp.Diagnostics)
}

func (r *AgentListResource) List(ctx context.Context, req list.ListRequest, stream *list.ListResultsStream) {
	var config AgentListResourceModel
	diags := req.Config.Get(ctx, &config)
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	agents, err := r.client.ListAgents(ctx, config.WorkspaceID.ValueString())
	if err != nil {
		stream.Results = listFailed("Could not list the agents", err)
		return
	}

	stream.Results = func(push func(list.ListResult) bool) {
		for _, agent := range limited(ofTeam(agents, config.TeamID.ValueString(), func(each client.Agent) string { return each.TeamID }), req.Limit) {
			if !push(listResult(ctx, req, agent.ID, agent.Address, agentModel(agent, nil))) {
				return
			}
		}
	}
}
