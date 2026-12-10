package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/usespotlightai/terraform-provider-spotlight/internal/client"
	"github.com/usespotlightai/terraform-provider-spotlight/internal/fieldpath"
)

var (
	_ resource.Resource                   = &MemoriesResource{}
	_ resource.ResourceWithConfigure      = &MemoriesResource{}
	_ resource.ResourceWithImportState    = &MemoriesResource{}
	_ resource.ResourceWithIdentity       = &MemoriesResource{}
	_ resource.ResourceWithValidateConfig = &MemoriesResource{}
)

// NewMemoriesResource returns the spotlight_memories resource.
func NewMemoriesResource() resource.Resource {
	return &MemoriesResource{}
}

// MemoriesResource is the spotlight_memories resource.
type MemoriesResource struct {
	client *client.Client
}

// MemoriesResourceModel is a spotlight_memories as Terraform stores it.
type MemoriesResourceModel struct {
	ID       types.String `tfsdk:"id"`
	Version  types.Int64  `tfsdk:"version"`
	Address  types.String `tfsdk:"address"`
	TeamID   types.String `tfsdk:"team_id"`
	Line     types.String `tfsdk:"line"`
	Station  types.String `tfsdk:"station"`
	Source   types.Object `tfsdk:"source"`
	Files    types.Map    `tfsdk:"files"`
	Writable types.Bool   `tfsdk:"writable"`
	Warnings types.List   `tfsdk:"warnings"`
}

const (
	memoriesLine    = "line"
	memoriesSource  = "source"
	memoriesWarning = "warnings"
)

var (
	memoriesFields      = fieldpath.Locator{Schema: memoriesSchema().Type()}
	memoriesSourceTypes = attributeTypesAt(memoriesSchema().Type(), memoriesSource)
	memoriesWarningType = types.ObjectType{AttrTypes: map[string]attr.Type{
		"path":    types.StringType,
		"message": types.StringType,
	}}
)

func (r *MemoriesResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_memories"
}

func (r *MemoriesResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = memoriesSchema()
}

func memoriesSchema() schema.Schema {
	return schema.Schema{
		MarkdownDescription: "The standing memories of a team, of one of its lines, or of one station of a line: one markdown file each, usually read with `file()` from a folder. " +
			"A team, a line and a station each have at most one. Agents at work there are briefed with them and can recall them by key: the file name, after the line and station when they are set, as in `delivery/implementation/upload-retries`. " +
			"`terraform plan` checks the files. Import it as `<workspace id>/<team key>`, `<workspace id>/<team key>/<line key>` or `<workspace id>/<team key>/<line key>/<station key>`.",
		Attributes: map[string]schema.Attribute{
			"id":      idAttribute("memory set"),
			"version": versionAttribute("memory set"),
			"address": addressAttribute("core/delivery/implementation"),
			"team_id": ownerAttribute("team", "memory set"),
			memoriesLine: schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "The key of the line the memories apply to; the whole team when left out. Changing it replaces the memory set.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"station": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "The key of the station of `line` the memories apply to; the whole line when left out. It needs `line`. Changing it replaces the memory set.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:          []validator.String{stringvalidator.AlsoRequires(path.MatchRoot(memoriesLine))},
			},
			memoriesSource: schema.SingleNestedAttribute{
				Optional: true,
				MarkdownDescription: "The folder the files come from. When its `.md` files at the head of the repository's default branch match `files` byte for byte, " +
					"Spotlight opens pull requests there that add the memories agents propose.",
				Attributes: map[string]schema.Attribute{
					"repository": schema.StringAttribute{
						Required:            true,
						MarkdownDescription: "The repository, as `owner/name`.",
					},
					"path": schema.StringAttribute{
						Required:            true,
						MarkdownDescription: "The folder, from the repository root, with no trailing slash.",
					},
				},
			},
			"files": schema.MapAttribute{
				Required:    true,
				ElementType: types.StringType,
				MarkdownDescription: "Each memory by its name, which is lowercase letters, digits, `-` and `_` with no `.md`. " +
					"A memory is markdown: optional frontmatter that names a `repository` and the `paths` in it the memory is about, then what to remember in 1 to 1,000 characters.",
			},
			"writable": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Whether Spotlight can open pull requests that add memories in `source`: false when `source` is left out, or when its files did not match `files` at the last apply.",
			},
			memoriesWarning: schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "What Spotlight warns about at the last read, as when `source` does not match `files`, or `line` or `station` no longer exists.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"path":    schema.StringAttribute{Computed: true, MarkdownDescription: "The attribute it is about, as in `source`; empty for the whole memory set."},
						"message": schema.StringAttribute{Computed: true, MarkdownDescription: "What is wrong."},
					},
				},
			},
		},
	}
}

func (r *MemoriesResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema("memory set")
}

func (r *MemoriesResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientOf(req.ProviderData, &resp.Diagnostics)
}

// ValidateConfig checks the memory set as an apply would when the provider is
// configured and every value is known, as during a plan.
func (r *MemoriesResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	if r.client == nil || !req.Config.Raw.IsFullyKnown() {
		return
	}

	var config MemoriesResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in, diags := memoriesInput(ctx, config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	checked, err := r.client.CheckMemorySet(ctx, config.TeamID.ValueString(), in)
	if err != nil {
		resp.Diagnostics.AddWarning("Memories were not checked", fmt.Sprintf("Spotlight could not check the memory set, so the apply checks it instead: %s", err))

		return
	}

	for _, each := range checked.Problems {
		located := memoriesFields.Locate(each.Path)
		if located.IsRoot() {
			resp.Diagnostics.AddError("Invalid memory set", each.Message)

			continue
		}
		resp.Diagnostics.AddAttributeError(located.Path, "Invalid memory set at "+located.Written, each.Message)
	}

	addAPIWarnings(&resp.Diagnostics, "memory set", checked.Warnings, memoriesFields)
}

func (r *MemoriesResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan MemoriesResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in, diags := memoriesInput(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	set, err := r.client.CreateMemorySet(ctx, plan.TeamID.ValueString(), in)
	if err != nil {
		addAPIError(&resp.Diagnostics, "Could not create the memory set", err, memoriesFields, client.ScopeConfigure)
		return
	}

	addAPIWarnings(&resp.Diagnostics, "memory set", set.Warnings, memoriesFields)
	resp.Diagnostics.Append(resp.State.Set(ctx, memoriesModel(set, &plan))...)
	resp.Diagnostics.Append(setIdentity(ctx, resp.Identity, set.ID)...)
	resp.Diagnostics.Append(rememberAnswer(ctx, resp.Private, set.MemorySetInput)...)
}

func (r *MemoriesResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state MemoriesResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	set, err := r.client.ReadMemorySet(ctx, state.ID.ValueString())
	if client.IsNotFound(err) {
		removed(ctx, resp, state.ID.ValueString())
		return
	}
	if err != nil {
		addAPIError(&resp.Diagnostics, "Could not read the memory set", err, memoriesFields, client.ScopeRead)
		return
	}

	prior := &state
	if !answerUnchanged(ctx, req.Private, set.MemorySetInput) {
		prior = nil
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, memoriesModel(set, prior))...)
	resp.Diagnostics.Append(setIdentity(ctx, resp.Identity, set.ID)...)
	resp.Diagnostics.Append(rememberAnswer(ctx, resp.Private, set.MemorySetInput)...)
}

func (r *MemoriesResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state MemoriesResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in, diags := memoriesInput(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	set, err := r.client.UpdateMemorySet(ctx, state.ID.ValueString(), state.Version.ValueInt64(), in)
	if err != nil {
		addAPIError(&resp.Diagnostics, "Could not update the memory set", err, memoriesFields, client.ScopeConfigure)
		return
	}

	addAPIWarnings(&resp.Diagnostics, "memory set", set.Warnings, memoriesFields)
	resp.Diagnostics.Append(resp.State.Set(ctx, memoriesModel(set, &plan))...)
	resp.Diagnostics.Append(setIdentity(ctx, resp.Identity, set.ID)...)
	resp.Diagnostics.Append(rememberAnswer(ctx, resp.Private, set.MemorySetInput)...)
}

func (r *MemoriesResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state MemoriesResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteMemorySet(ctx, state.ID.ValueString(), state.Version.ValueInt64())
	if err != nil && !client.IsNotFound(err) {
		addAPIError(&resp.Diagnostics, "Could not delete the memory set", err, memoriesFields, client.ScopeConfigure)
	}
}

func (r *MemoriesResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	target, ok := importTargetOf(ctx, req, &resp.Diagnostics, "<workspace id>/core/delivery/implementation")
	if !ok {
		return
	}

	var set client.MemorySet
	var err error
	if target.byID() {
		set, err = r.client.ReadMemorySet(ctx, target.id)
	} else {
		set, err = r.client.ImportMemorySet(ctx, target.workspaceID, target.address)
	}
	if err != nil {
		addAPIError(&resp.Diagnostics, "Could not import the memory set at "+target.String(), err, fieldpath.Locator{}, client.ScopeRead)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, memoriesModel(set, nil))...)
	resp.Diagnostics.Append(setIdentity(ctx, resp.Identity, set.ID)...)
	resp.Diagnostics.Append(rememberAnswer(ctx, resp.Private, set.MemorySetInput)...)
}

func memoriesInput(ctx context.Context, model MemoriesResourceModel) (client.MemorySetInput, diag.Diagnostics) {
	files := map[string]string{}
	diags := model.Files.ElementsAs(ctx, &files, false)

	in := client.MemorySetInput{
		Line:    model.Line.ValueStringPointer(),
		Station: model.Station.ValueStringPointer(),
		Files:   files,
	}

	if !model.Source.IsNull() && !model.Source.IsUnknown() {
		attributes := model.Source.Attributes()
		repository, _ := attributes["repository"].(types.String)
		folder, _ := attributes["path"].(types.String)
		in.Source = &client.MemorySetSource{Repository: repository.ValueString(), Path: folder.ValueString()}
	}

	return in, diags
}

func memoriesModel(set client.MemorySet, prior *MemoriesResourceModel) MemoriesResourceModel {
	model := MemoriesResourceModel{
		ID:       types.StringValue(set.ID),
		Version:  types.Int64Value(set.Version),
		Address:  types.StringValue(set.Address),
		TeamID:   types.StringValue(set.TeamID),
		Line:     types.StringPointerValue(set.Line),
		Station:  types.StringPointerValue(set.Station),
		Source:   memoriesSourceValue(set.Source),
		Files:    stringMap(set.Files),
		Writable: types.BoolValue(set.Writable),
		Warnings: memoriesWarningsValue(set.Warnings),
	}

	if prior != nil {
		model.Files = prior.Files
		model.Source = prior.Source
	}

	return model
}

func memoriesSourceValue(source *client.MemorySetSource) types.Object {
	if source == nil {
		return types.ObjectNull(memoriesSourceTypes)
	}

	return types.ObjectValueMust(memoriesSourceTypes, map[string]attr.Value{
		"repository": types.StringValue(source.Repository),
		"path":       types.StringValue(source.Path),
	})
}

func memoriesWarningsValue(warnings []client.FieldError) types.List {
	values := make([]attr.Value, 0, len(warnings))
	for _, each := range warnings {
		values = append(values, types.ObjectValueMust(memoriesWarningType.AttrTypes, map[string]attr.Value{
			"path":    types.StringValue(memoriesFields.Locate(each.Path).Written),
			"message": types.StringValue(each.Message),
		}))
	}

	return types.ListValueMust(memoriesWarningType, values)
}
