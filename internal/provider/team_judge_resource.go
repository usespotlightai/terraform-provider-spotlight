package provider

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/usespotlightai/terraform-provider-spotlight/internal/client"
	"github.com/usespotlightai/terraform-provider-spotlight/internal/fieldpath"
)

var (
	_ resource.Resource                = &TeamJudgeResource{}
	_ resource.ResourceWithConfigure   = &TeamJudgeResource{}
	_ resource.ResourceWithImportState = &TeamJudgeResource{}
	_ resource.ResourceWithIdentity    = &TeamJudgeResource{}
)

// NewTeamJudgeResource returns the spotlight_team_judge resource.
func NewTeamJudgeResource() resource.Resource {
	return &TeamJudgeResource{}
}

// TeamJudgeResource is the spotlight_team_judge resource.
type TeamJudgeResource struct {
	client *client.Client
}

// TeamJudgeResourceModel is a spotlight_team_judge as Terraform stores it.
type TeamJudgeResourceModel struct {
	ID      types.String `tfsdk:"id"`
	Version types.Int64  `tfsdk:"version"`
	Address types.String `tfsdk:"address"`
	TeamID  types.String `tfsdk:"team_id"`
	Harness types.String `tfsdk:"harness"`
	Profile types.String `tfsdk:"profile"`
	Model   types.String `tfsdk:"model"`
	Effort  types.String `tfsdk:"effort"`
}

var teamJudgeFields = fieldpath.Locator{Schema: teamJudgeSchema().Type()}

func (r *TeamJudgeResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_team_judge"
}

func (r *TeamJudgeResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = teamJudgeSchema()
}

func teamJudgeRequired(description string) schema.StringAttribute {
	return schema.StringAttribute{
		Required:            true,
		Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
		MarkdownDescription: description,
	}
}

func teamJudgeSchema() schema.Schema {
	return schema.Schema{
		MarkdownDescription: "The team's replay judge, one per team. Every judging session of the team, for replays, calibrations and searches, runs on this harness, profile, model and effort, whatever harness the judged run used. " +
			"Spotlight has no default, so a team without a judge has its judging held, and its calibrations and searches wait. " +
			"A judge runs no tools: its profile should carry no MCP servers, secrets or native tool settings. Changing the judge makes the team's readings stale and asks for recalibration. " +
			"Import it as `<workspace id>/<team key>`.",
		Attributes: map[string]schema.Attribute{
			"id":      idAttribute("judge"),
			"version": versionAttribute("judge"),
			"address": addressAttribute("core"),
			"team_id": ownerAttribute("team", "judge"),
			"harness": teamJudgeRequired("The agent harness that judges, as in `claude-code`."),
			"profile": teamJudgeRequired("The harness profile of the same team that judging sessions run with, by key, as in `spotlight_harness_profile.core_judge.key`. The profile cannot be deleted while the judge names it."),
			"model":   teamJudgeRequired("The model id the harness judges with, such as `claude-opus-5-5`; Spotlight refuses an alias such as `opus`."),
			"effort": schema.StringAttribute{
				Required:            true,
				Validators:          []validator.String{stringvalidator.OneOf(lineEfforts...)},
				MarkdownDescription: "How hard the judge thinks: `" + strings.Join(lineEfforts, "`, `") + "`.",
			},
		},
	}
}

func (r *TeamJudgeResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema("team judge")
}

func (r *TeamJudgeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientOf(req.ProviderData, &resp.Diagnostics)
}

func (r *TeamJudgeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan TeamJudgeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	judge, err := r.client.CreateTeamJudge(ctx, plan.TeamID.ValueString(), teamJudgeInput(plan))
	if err != nil {
		addAPIError(&resp.Diagnostics, "Could not create the team judge", err, teamJudgeFields, client.ScopeConfigure)
		return
	}

	addAPIWarnings(&resp.Diagnostics, "team judge", judge.Warnings, teamJudgeFields)
	resp.Diagnostics.Append(resp.State.Set(ctx, teamJudgeModel(judge, &plan))...)
	resp.Diagnostics.Append(setIdentity(ctx, resp.Identity, judge.ID)...)
	resp.Diagnostics.Append(rememberAnswer(ctx, resp.Private, teamJudgeSettable(judge))...)
}

func (r *TeamJudgeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state TeamJudgeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	judge, err := r.client.ReadTeamJudge(ctx, state.ID.ValueString())
	if client.IsNotFound(err) {
		removed(ctx, resp, state.ID.ValueString())
		return
	}
	if err != nil {
		addAPIError(&resp.Diagnostics, "Could not read the team judge", err, teamJudgeFields, client.ScopeRead)
		return
	}

	prior := &state
	if !answerUnchanged(ctx, req.Private, teamJudgeSettable(judge)) {
		prior = nil
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, teamJudgeModel(judge, prior))...)
	resp.Diagnostics.Append(setIdentity(ctx, resp.Identity, judge.ID)...)
	resp.Diagnostics.Append(rememberAnswer(ctx, resp.Private, teamJudgeSettable(judge))...)
}

func (r *TeamJudgeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state TeamJudgeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	judge, err := r.client.UpdateTeamJudge(ctx, state.ID.ValueString(), state.Version.ValueInt64(), teamJudgeInput(plan))
	if err != nil {
		addAPIError(&resp.Diagnostics, "Could not update the team judge", err, teamJudgeFields, client.ScopeConfigure)
		return
	}

	addAPIWarnings(&resp.Diagnostics, "team judge", judge.Warnings, teamJudgeFields)
	resp.Diagnostics.Append(resp.State.Set(ctx, teamJudgeModel(judge, &plan))...)
	resp.Diagnostics.Append(setIdentity(ctx, resp.Identity, judge.ID)...)
	resp.Diagnostics.Append(rememberAnswer(ctx, resp.Private, teamJudgeSettable(judge))...)
}

func (r *TeamJudgeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state TeamJudgeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteTeamJudge(ctx, state.ID.ValueString(), state.Version.ValueInt64())
	if err != nil && !client.IsNotFound(err) {
		addAPIError(&resp.Diagnostics, "Could not delete the team judge", err, teamJudgeFields, client.ScopeConfigure)
	}
}

func (r *TeamJudgeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	target, ok := importTargetOf(ctx, req, &resp.Diagnostics, "<workspace id>/core")
	if !ok {
		return
	}

	var judge client.TeamJudge
	var err error
	if target.byID() {
		judge, err = r.client.ReadTeamJudge(ctx, target.id)
	} else {
		judge, err = r.client.ImportTeamJudge(ctx, target.workspaceID, target.address)
	}
	if err != nil {
		addAPIError(&resp.Diagnostics, "Could not import the team judge at "+target.String(), err, fieldpath.Locator{}, client.ScopeRead)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, teamJudgeModel(judge, nil))...)
	resp.Diagnostics.Append(setIdentity(ctx, resp.Identity, judge.ID)...)
	resp.Diagnostics.Append(rememberAnswer(ctx, resp.Private, teamJudgeSettable(judge))...)
}

func teamJudgeSettable(judge client.TeamJudge) any {
	return judge.TeamJudgeInput
}

func teamJudgeInput(plan TeamJudgeResourceModel) client.TeamJudgeInput {
	return client.TeamJudgeInput{
		Harness: plan.Harness.ValueString(),
		Profile: plan.Profile.ValueString(),
		Model:   plan.Model.ValueString(),
		Effort:  plan.Effort.ValueString(),
	}
}

func teamJudgeModel(judge client.TeamJudge, prior *TeamJudgeResourceModel) TeamJudgeResourceModel {
	model := TeamJudgeResourceModel{
		ID:      types.StringValue(judge.ID),
		Version: types.Int64Value(judge.Version),
		Address: types.StringValue(judge.Address),
		TeamID:  types.StringValue(judge.TeamID),
		Harness: types.StringValue(judge.Harness),
		Profile: types.StringValue(judge.Profile),
		Model:   types.StringValue(judge.Model),
		Effort:  types.StringValue(judge.Effort),
	}

	if prior != nil {
		model.Harness = prior.Harness
		model.Profile = prior.Profile
		model.Model = prior.Model
		model.Effort = prior.Effort
	}

	return model
}
