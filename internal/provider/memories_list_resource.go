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
	_ list.ListResource              = &MemoriesListResource{}
	_ list.ListResourceWithConfigure = &MemoriesListResource{}
)

// NewMemoriesListResource returns the spotlight_memories list resource.
func NewMemoriesListResource() list.ListResource {
	return &MemoriesListResource{}
}

// MemoriesListResource lists the memory sets in a workspace.
type MemoriesListResource struct {
	client *client.Client
}

// MemoriesListResourceModel is the spotlight_memories list block's config.
type MemoriesListResourceModel struct {
	WorkspaceID types.String `tfsdk:"workspace_id"`
	TeamID      types.String `tfsdk:"team_id"`
}

func (r *MemoriesListResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_memories"
}

func (r *MemoriesListResource) ListResourceConfigSchema(_ context.Context, _ list.ListResourceSchemaRequest, resp *list.ListResourceSchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists the memory sets in a workspace.",
		Attributes: map[string]schema.Attribute{
			"workspace_id": workspaceIDListAttribute(),
			"team_id":      teamIDListAttribute(),
		},
	}
}

func (r *MemoriesListResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientOf(req.ProviderData, &resp.Diagnostics)
}

func (r *MemoriesListResource) List(ctx context.Context, req list.ListRequest, stream *list.ListResultsStream) {
	var config MemoriesListResourceModel
	diags := req.Config.Get(ctx, &config)
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	sets, err := r.client.ListMemorySets(ctx, config.WorkspaceID.ValueString())
	if err != nil {
		stream.Results = listFailed("Could not list the memory sets", err)
		return
	}

	stream.Results = func(push func(list.ListResult) bool) {
		for _, set := range limited(ofTeam(sets, config.TeamID.ValueString(), func(each client.MemorySet) string { return each.TeamID }), req.Limit) {
			if !push(listResult(ctx, req, set.ID, set.Address, memoriesModel(set, nil))) {
				return
			}
		}
	}
}
