package provider

import (
	"context"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/objectvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/usespotlightai/terraform-provider-spotlight/internal/client"
	"github.com/usespotlightai/terraform-provider-spotlight/internal/fieldpath"
)

var (
	_ resource.Resource                = &AgentResource{}
	_ resource.ResourceWithConfigure   = &AgentResource{}
	_ resource.ResourceWithImportState = &AgentResource{}
	_ resource.ResourceWithIdentity    = &AgentResource{}
)

// NewAgentResource returns the spotlight_agent resource.
func NewAgentResource() resource.Resource {
	return &AgentResource{}
}

// AgentResource is the spotlight_agent resource.
type AgentResource struct {
	client *client.Client
}

// AgentResourceModel is a spotlight_agent as Terraform stores it.
type AgentResourceModel struct {
	ID             types.String   `tfsdk:"id"`
	Version        types.Int64    `tfsdk:"version"`
	Address        types.String   `tfsdk:"address"`
	ManagedBy      types.String   `tfsdk:"managed_by"`
	TeamID         types.String   `tfsdk:"team_id"`
	Key            types.String   `tfsdk:"key"`
	Name           types.String   `tfsdk:"name"`
	Role           types.String   `tfsdk:"role"`
	Prompt         types.String   `tfsdk:"prompt"`
	Harness        types.String   `tfsdk:"harness"`
	Model          types.String   `tfsdk:"model"`
	Effort         types.String   `tfsdk:"effort"`
	Repositories   types.Set      `tfsdk:"repositories"`
	Tools          types.Set      `tfsdk:"tools"`
	MonthlyCeiling types.Int64    `tfsdk:"monthly_ceiling"`
	Avatar         *agentAvatar   `tfsdk:"avatar"`
	Tasks          *agentTasks    `tfsdk:"tasks"`
	Routines       []agentRoutine `tfsdk:"routine"`
}

type agentAvatar struct {
	Shape types.String `tfsdk:"shape"`
	Color types.String `tfsdk:"color"`
}

type agentTasks struct {
	Lines   types.Set    `tfsdk:"lines"`
	File    types.String `tfsdk:"file"`
	MaxOpen types.Int64  `tfsdk:"max_open"`
}

type agentRoutine struct {
	Key         types.String `tfsdk:"key"`
	Cron        types.String `tfsdk:"cron"`
	Timezone    types.String `tfsdk:"timezone"`
	On          types.String `tfsdk:"on"`
	Match       types.Map    `tfsdk:"match"`
	Instruction types.String `tfsdk:"instruction"`
}

const agentManagedByTerraform = "terraform"

const (
	agentMonthlyCeiling     = 50
	agentMostMonthlyCeiling = 999_999
	agentMaxOpen            = 2
	agentMostMaxOpen        = 20
	agentFile               = "automatic"
)

var (
	agentShapes  = []string{"flower", "diamond", "square", "clover", "star"}
	agentColors  = []string{"amber", "red", "blue", "green", "purple", "pink", "teal", "orange", "brown"}
	agentFilings = []string{agentFile, "propose"}
	agentName    = regexp.MustCompile(`^\s*\p{L}[\p{L}\p{M}\p{N}-]*\s*$`)
)

// agentBlocks are the lists of objects in the API that Terraform writes as
// repeated blocks.
var agentBlocks = map[string]string{"routines": "routine"}

var agentFields = fieldpath.Locator{Schema: agentSchema().Type(), Renames: agentBlocks}

func (r *AgentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_agent"
}

func (r *AgentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = agentSchema()
}

func agentOneOf(options []string) string {
	return "`" + strings.Join(options, "`, `") + "`"
}

func agentSchema() schema.Schema {
	return schema.Schema{
		MarkdownDescription: "A named agent of a team, such as Juno: who it is, what it runs on, and what it may use and spend. Import it as `<workspace id>/<team key>/<key>`.\n\n" +
			"People in the app can pause and resume an agent that Terraform manages, but they can't change or delete it.\n\n" +
			"~> **Destroying an agent is final.** Spotlight deletes its team chats, its notebook, its routines and the artifacts its team can see. A change of `key` or `team_id` destroys the agent and creates a new one.",
		Attributes: map[string]schema.Attribute{
			"id":      idAttribute("agent"),
			"version": versionAttribute("agent"),
			"address": addressAttribute("core/juno"),
			"managed_by": schema.StringAttribute{
				Computed:            true,
				Default:             stringdefault.StaticString(agentManagedByTerraform),
				MarkdownDescription: "Where the team changes the agent: `app` or `terraform`. An imported agent that was added in the app shows a change to `terraform`: the apply takes it over.",
			},
			"team_id": ownerAttribute("team", "agent"),
			"key":     immutableAttribute("What Terraform calls the agent, in lower case words joined by dashes, as in `juno`. It stays when the agent gets another `name`.", "agent"),
			"name": schema.StringAttribute{
				Required: true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(agentName, "must be one word that starts with a letter, as in Juno"),
				},
				MarkdownDescription: "What people call the agent and tag it by, as in `Juno`. One word of at most 24 characters that starts with a letter. No other agent in the workspace may have it, in any case. After a rename, only the new name works in a tag.",
			},
			"role": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString(""),
				MarkdownDescription: "What the agent does, in at most 80 characters, as in `Fixes flaky tests`.",
			},
			"prompt": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString(""),
				MarkdownDescription: "How the agent must work, usually read with `file()`. Spotlight briefs the agent first, then adds this. At most 20,000 characters.",
			},
			"harness": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				MarkdownDescription: "The agent harness it runs on, as in `claude-code`. When left out, the agent keeps the one it has, or gets the first one that its team can use.",
			},
			"model": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "The model the harness uses, as in `claude-opus-5-5`. The harness's default when left out.",
			},
			"effort": lineEffort(),
			"repositories": schema.SetAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "The repositories the agent may use, as `owner/name`. Every repository of its team when left out.",
			},
			"tools": stringSetAttribute("The tools the agent may use: an integration with all its tools, as in `spotlight_integration.sentry.integration`, or one tool, as in `spotlight_integration.sentry.tools[\"get-issue\"]`. No others when left out."),
			"monthly_ceiling": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(agentMonthlyCeiling),
				Validators:          []validator.Int64{int64validator.Between(1, agentMostMonthlyCeiling)},
				MarkdownDescription: "The most the agent may spend in a calendar month on work it starts by itself, in whole US dollars. At its ceiling it still answers people. 50 when left out.",
			},
		},
		Blocks: map[string]schema.Block{
			"avatar": schema.SingleNestedBlock{
				MarkdownDescription: "What the agent looks like. An avatar sets `shape` and `color`. When left out, the agent keeps the one it has, or gets one that no other agent of its team has.",
				Validators: []validator.Object{
					objectvalidator.AlsoRequires(path.MatchRelative().AtName("shape"), path.MatchRelative().AtName("color")),
				},
				Attributes: map[string]schema.Attribute{
					"shape": schema.StringAttribute{
						Optional:            true,
						Validators:          []validator.String{stringvalidator.OneOf(agentShapes...)},
						MarkdownDescription: agentOneOf(agentShapes) + ".",
					},
					"color": schema.StringAttribute{
						Optional:            true,
						Validators:          []validator.String{stringvalidator.OneOf(agentColors...)},
						MarkdownDescription: agentOneOf(agentColors) + ".",
					},
				},
			},
			"tasks": schema.SingleNestedBlock{
				MarkdownDescription: "How the agent starts tasks. When left out, it proposes every task to its team.",
				Attributes: map[string]schema.Attribute{
					"lines": stringSetAttribute("The lines the agent may start tasks on by itself, by key, as in `spotlight_line.delivery.key`. On other lines it proposes them."),
					"file": schema.StringAttribute{
						Optional:            true,
						Computed:            true,
						Default:             stringdefault.StaticString(agentFile),
						Validators:          []validator.String{stringvalidator.OneOf(agentFilings...)},
						MarkdownDescription: "`automatic`, to start tasks on `lines` by itself, or `propose`, to propose every task. `automatic` when left out.",
					},
					"max_open": schema.Int64Attribute{
						Optional:            true,
						Computed:            true,
						Default:             int64default.StaticInt64(agentMaxOpen),
						Validators:          []validator.Int64{int64validator.Between(1, agentMostMaxOpen)},
						MarkdownDescription: "How many tasks that it started may be open at once, from 1 to 20. Above that, it proposes them. 2 when left out.",
					},
				},
			},
			"routine": schema.ListNestedBlock{
				MarkdownDescription: "Work the agent does on a schedule or after an event. A routine sets either `cron` or `on`. Routines that people ask the agent for in a chat are not listed here, and Terraform leaves them alone.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"key": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "Names the routine within the agent, in lower case words joined by dashes, as in `shared-causes`.",
						},
						"cron": schema.StringAttribute{
							Optional:            true,
							Validators:          []validator.String{stringvalidator.ExactlyOneOf(path.MatchRelative().AtParent().AtName("on"))},
							MarkdownDescription: "When the routine starts, in five cron fields, as in `0 8 * * 1-5`. At least 15 minutes pass between two starts.",
						},
						"timezone": schema.StringAttribute{
							Optional:            true,
							Validators:          []validator.String{stringvalidator.AlsoRequires(path.MatchRelative().AtParent().AtName("cron"))},
							MarkdownDescription: "The time zone of `cron`, as in `Europe/Luxembourg`. UTC when left out.",
						},
						"on": schema.StringAttribute{
							Optional:            true,
							MarkdownDescription: "The event that starts the routine, as in `github.checks.failed`.",
						},
						"match": agentMatchAttribute(),
						"instruction": schema.StringAttribute{
							Required:            true,
							Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
							MarkdownDescription: "What the agent must do then, in at most 4,000 characters.",
						},
					},
				},
			},
		},
	}
}

func agentMatchAttribute() schema.MapAttribute {
	match := stringMapAttribute("What the event must say, by field, as in `{ branch = \"main\" }`. Every event of that name starts the routine when left out.")
	match.Validators = []validator.Map{mapvalidator.AlsoRequires(path.MatchRelative().AtParent().AtName("on"))}

	return match
}

func (r *AgentResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema("agent")
}

func (r *AgentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientOf(req.ProviderData, &resp.Diagnostics)
}

func (r *AgentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan AgentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in, diags := agentInput(plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	agent, err := r.client.CreateAgent(ctx, plan.TeamID.ValueString(), in)
	if err != nil {
		addAPIError(&resp.Diagnostics, "Could not create the agent", err, agentFields, client.ScopeConfigure)
		return
	}

	addAPIWarnings(&resp.Diagnostics, "agent", agent.Warnings, agentFields)
	resp.Diagnostics.Append(resp.State.Set(ctx, agentModel(agent, &plan))...)
	resp.Diagnostics.Append(setIdentity(ctx, resp.Identity, agent.ID)...)
	resp.Diagnostics.Append(rememberAnswer(ctx, resp.Private, agentSettable(agent))...)
}

func (r *AgentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state AgentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	agent, err := r.client.ReadAgent(ctx, state.ID.ValueString())
	if client.IsNotFound(err) {
		removed(ctx, resp, state.ID.ValueString())
		return
	}
	if err != nil {
		addAPIError(&resp.Diagnostics, "Could not read the agent", err, agentFields, client.ScopeRead)
		return
	}

	prior := &state
	if !answerUnchanged(ctx, req.Private, agentSettable(agent)) {
		prior = nil
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, agentModel(agent, prior))...)
	resp.Diagnostics.Append(setIdentity(ctx, resp.Identity, agent.ID)...)
	resp.Diagnostics.Append(rememberAnswer(ctx, resp.Private, agentSettable(agent))...)
}

func (r *AgentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state AgentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in, diags := agentInput(plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	agent, err := r.client.UpdateAgent(ctx, state.ID.ValueString(), state.Version.ValueInt64(), in)
	if err != nil {
		addAPIError(&resp.Diagnostics, "Could not update the agent", err, agentFields, client.ScopeConfigure)
		return
	}

	addAPIWarnings(&resp.Diagnostics, "agent", agent.Warnings, agentFields)
	resp.Diagnostics.Append(resp.State.Set(ctx, agentModel(agent, &plan))...)
	resp.Diagnostics.Append(setIdentity(ctx, resp.Identity, agent.ID)...)
	resp.Diagnostics.Append(rememberAnswer(ctx, resp.Private, agentSettable(agent))...)
}

func (r *AgentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state AgentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteAgent(ctx, state.ID.ValueString(), state.Version.ValueInt64())
	if err != nil && !client.IsNotFound(err) {
		addAPIError(&resp.Diagnostics, "Could not delete the agent", err, agentFields, client.ScopeConfigure)
	}
}

func (r *AgentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	target, ok := importTargetOf(ctx, req, &resp.Diagnostics, "<workspace id>/core/juno")
	if !ok {
		return
	}

	var agent client.Agent
	var err error
	if target.byID() {
		agent, err = r.client.ReadAgent(ctx, target.id)
	} else {
		agent, err = r.client.ImportAgent(ctx, target.workspaceID, target.address)
	}
	if err != nil {
		addAPIError(&resp.Diagnostics, "Could not import the agent at "+target.String(), err, fieldpath.Locator{}, client.ScopeRead)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, agentModel(agent, nil))...)
	resp.Diagnostics.Append(setIdentity(ctx, resp.Identity, agent.ID)...)
	resp.Diagnostics.Append(rememberAnswer(ctx, resp.Private, agentSettable(agent))...)
}

// agentSettable leaves out the harness, because Spotlight can give the agent
// one after the write. That must not look like a change to the other
// attributes.
func agentSettable(agent client.Agent) any {
	settable := agent.AgentInput
	settable.Harness = nil

	return settable
}

func agentInput(plan AgentResourceModel) (client.AgentInput, diag.Diagnostics) {
	var diags diag.Diagnostics

	in := client.AgentInput{
		Key:            plan.Key.ValueString(),
		Name:           plan.Name.ValueString(),
		Role:           plan.Role.ValueString(),
		Prompt:         plan.Prompt.ValueString(),
		Harness:        agentText(plan.Harness),
		Model:          agentText(plan.Model),
		Effort:         agentText(plan.Effort),
		Tools:          stringsIn(plan.Tools, &diags),
		MonthlyCeiling: plan.MonthlyCeiling.ValueInt64(),
		Routines:       make([]client.AgentRoutine, 0, len(plan.Routines)),
	}

	if !plan.Repositories.IsNull() {
		repositories := stringsIn(plan.Repositories, &diags)
		in.Repositories = &repositories
	}

	if plan.Avatar != nil {
		in.Avatar = &client.AgentAvatar{Shape: plan.Avatar.Shape.ValueString(), Color: plan.Avatar.Color.ValueString()}
	}

	if plan.Tasks != nil {
		in.Tasks = &client.AgentTasks{
			Lines:   stringsIn(plan.Tasks.Lines, &diags),
			File:    plan.Tasks.File.ValueString(),
			MaxOpen: plan.Tasks.MaxOpen.ValueInt64(),
		}
	}

	for _, each := range plan.Routines {
		in.Routines = append(in.Routines, client.AgentRoutine{
			Key:         each.Key.ValueString(),
			Cron:        agentText(each.Cron),
			Timezone:    agentText(each.Timezone),
			On:          agentText(each.On),
			Match:       stringMapIn(each.Match, &diags),
			Instruction: each.Instruction.ValueString(),
		})
	}

	return in, diags
}

// agentText returns nil for a value that Spotlight decides.
func agentText(value types.String) *string {
	if value.IsUnknown() {
		return nil
	}

	return value.ValueStringPointer()
}

func agentModel(agent client.Agent, prior *AgentResourceModel) AgentResourceModel {
	model := AgentResourceModel{
		ID:             types.StringValue(agent.ID),
		Version:        types.Int64Value(agent.Version),
		Address:        types.StringValue(agent.Address),
		ManagedBy:      types.StringValue(agent.ManagedBy),
		TeamID:         types.StringValue(agent.TeamID),
		Key:            types.StringValue(agent.Key),
		Name:           types.StringValue(agent.Name),
		Role:           types.StringValue(agent.Role),
		Prompt:         types.StringValue(agent.Prompt),
		Harness:        types.StringPointerValue(agent.Harness),
		Model:          types.StringPointerValue(agent.Model),
		Effort:         types.StringPointerValue(agent.Effort),
		Repositories:   types.SetNull(types.StringType),
		Tools:          stringSet(agent.Tools),
		MonthlyCeiling: types.Int64Value(agent.MonthlyCeiling),
	}

	if prior != nil {
		model.Key = prior.Key
		model.Name = prior.Name
		model.Role = prior.Role
		model.Prompt = prior.Prompt
		model.Model = prior.Model
		model.Effort = prior.Effort
		model.Repositories = prior.Repositories
		model.Tools = prior.Tools
		model.MonthlyCeiling = prior.MonthlyCeiling
		model.Avatar = prior.Avatar
		model.Tasks = prior.Tasks
		model.Routines = prior.Routines

		return model
	}

	if agent.Repositories != nil {
		model.Repositories = stringSet(*agent.Repositories)
	}

	model.Avatar = &agentAvatar{Shape: types.StringValue(agent.Avatar.Shape), Color: types.StringValue(agent.Avatar.Color)}
	model.Tasks = &agentTasks{
		Lines:   stringSet(agent.Tasks.Lines),
		File:    types.StringValue(agent.Tasks.File),
		MaxOpen: types.Int64Value(agent.Tasks.MaxOpen),
	}

	model.Routines = make([]agentRoutine, 0, len(agent.Routines))
	for _, each := range agent.Routines {
		model.Routines = append(model.Routines, agentRoutine{
			Key:         types.StringValue(each.Key),
			Cron:        types.StringPointerValue(each.Cron),
			Timezone:    types.StringPointerValue(each.Timezone),
			On:          types.StringPointerValue(each.On),
			Match:       stringMap(each.Match),
			Instruction: types.StringValue(each.Instruction),
		})
	}

	return model
}
