package provider

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/float64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/objectvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/float64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/usespotlightai/terraform-provider-spotlight/internal/client"
	"github.com/usespotlightai/terraform-provider-spotlight/internal/fieldpath"
)

var (
	_ resource.Resource                   = &LineResource{}
	_ resource.ResourceWithConfigure      = &LineResource{}
	_ resource.ResourceWithImportState    = &LineResource{}
	_ resource.ResourceWithIdentity       = &LineResource{}
	_ resource.ResourceWithValidateConfig = &LineResource{}
)

// NewLineResource returns the spotlight_line resource.
func NewLineResource() resource.Resource {
	return &LineResource{}
}

// LineResource is the spotlight_line resource.
type LineResource struct {
	client *client.Client
}

// lineBlocks are the lists of objects in the API that Terraform writes as
// repeated blocks.
var lineBlocks = map[string]string{
	"repositories": "repository",
	"stations":     "station",
	"reactions":    "reaction",
	"alerts":       "alert",
}

var lineMeasures = []string{"sent_back_rate", "accepted_rate", "checks_failed_rate", "failed_rate", "merged_rate", "cost_per_run"}

const lineMostCeiling = 1000

const lineMostWarmSandboxes = 5

const lineAllClaims = 1

const (
	lineMaintenanceOpen       = 2
	lineMaintenanceSearchOpen = 1
	lineMostMaintenanceOpen   = 20
)

var lineMaintenanceFilings = []string{"ask", "automatic"}

const (
	lineCanaryShare       = 0.3
	lineCanaryLeastShare  = 0.2
	lineCanaryMostShare   = 0.5
	lineCanaryWindow      = "14d"
	lineCanaryMargin      = 0.05
	lineCanaryMostMargin  = 0.25
	lineCanaryHarmMargin  = 0.1
	lineCanaryOnPass      = "suggest"
	lineMaintenanceSearch = "automatic"
)

var lineCanaryPasses = []string{"suggest", "merge"}

const (
	lineSearchPeriod   = "7d"
	lineSearchCooldown = "3d"
)

const (
	// The least monthly ceiling Spotlight sizes for a line that leaves it out.
	lineSearchSizedMonthlyCeiling = 150
	// A canary ceiling left out holds this many searches at the line's search ceiling.
	lineCanaryMonthSearches  = 4
	lineMostSearchIterations = 10
	lineMostSearchRepeats    = 5

	lineSearchRequestsPerDay     = 3
	lineMostSearchRequestsPerDay = 20

	lineSearchCatastropheMargin = 0.25
	lineSearchGateTasks         = 6
	lineMostSearchGateTasks     = 30
	lineSearchGateWaitDays      = 21
	lineMostSearchGateWaitDays  = 90
)

var lineSearchObjectives = []string{"success", "cost"}

var lineEfforts = []string{"low", "medium", "high", "xhigh", "max"}

func lineEffort() schema.StringAttribute {
	return schema.StringAttribute{
		Optional:            true,
		Validators:          []validator.String{stringvalidator.OneOf(lineEfforts...)},
		MarkdownDescription: "How hard the agent thinks: `" + strings.Join(lineEfforts, "`, `") + "`.",
	}
}

var (
	lineCurrency         = regexp.MustCompile(`^[A-Z]{3}$`)
	lineSourceRepository = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}/[A-Za-z0-9._-]{1,100}$`)
	lineSourcePath       = regexp.MustCompile(`^(([^/\\]*[^./\\][^/\\]*|\.{3,})/)*[^/\\]+\.tf$`)
	lineDurationText     = regexp.MustCompile(`^(\d{1,6})([mhd])$`)
)

var lineFields = fieldpath.Locator{Schema: lineSchema().Type(), Renames: lineBlocks}

func (r *LineResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_line"
}

func (r *LineResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = lineSchema()
}

func lineOptional(description string) schema.StringAttribute {
	return schema.StringAttribute{Optional: true, MarkdownDescription: description}
}

const maxCommandLength = 65536

func lineCommand(description string) schema.StringAttribute {
	return schema.StringAttribute{
		Optional:            true,
		MarkdownDescription: description,
		Validators:          []validator.String{stringvalidator.LengthBetween(1, maxCommandLength)},
	}
}

func lineFlag(description string, fallback bool) schema.BoolAttribute {
	return schema.BoolAttribute{
		Optional:            true,
		Computed:            true,
		Default:             booldefault.StaticBool(fallback),
		MarkdownDescription: description,
	}
}

func lineDerived(description string) schema.BoolAttribute {
	return schema.BoolAttribute{Optional: true, Computed: true, MarkdownDescription: description}
}

func lineThreshold(description string, also ...validator.Float64) schema.Float64Attribute {
	return schema.Float64Attribute{
		Optional:            true,
		Validators:          append([]validator.Float64{float64validator.AtLeast(0)}, also...),
		MarkdownDescription: description,
	}
}

var lineDurationMinutes = map[string]int64{"m": 1, "h": 60, "d": 24 * 60}

const (
	lineShortestDuration = 60
	lineLongestDuration  = 365 * 24 * 60
)

func lineMinutes(text string) (int64, bool) {
	written := lineDurationText.FindStringSubmatch(text)
	if written == nil {
		return 0, false
	}

	amount, _ := strconv.ParseInt(written[1], 10, 64)

	return amount * lineDurationMinutes[written[2]], true
}

type lineDuration struct{}

func (lineDuration) Description(_ context.Context) string {
	return "A whole number of minutes, hours or days, as in 90m, 12h or 7d, from 1h to 365d."
}

func (v lineDuration) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (lineDuration) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	minutes, read := lineMinutes(req.ConfigValue.ValueString())
	if !read {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Duration", "Must be a whole number of minutes, hours or days, as in 90m, 12h or 7d.")
		return
	}

	if minutes < lineShortestDuration || minutes > lineLongestDuration {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Duration", "Must be from 1h to 365d.")
	}
}

func lineDurationAttribute(description, fallback string) schema.StringAttribute {
	return schema.StringAttribute{
		Optional:            true,
		Computed:            true,
		Default:             stringdefault.StaticString(fallback),
		Validators:          []validator.String{lineDuration{}},
		MarkdownDescription: description,
	}
}

// lineCanaryHarm checks that a canary's harm margin is at least its margin, as Spotlight does.
type lineCanaryHarm struct{}

func (lineCanaryHarm) Description(_ context.Context) string {
	return "The harm margin of a canary is at least its margin."
}

func (v lineCanaryHarm) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (lineCanaryHarm) ValidateObject(_ context.Context, req validator.ObjectRequest, resp *validator.ObjectResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	attributes := req.ConfigValue.Attributes()
	harm, harmSet := attributes["harm_margin"].(types.Float64)
	margin, marginSet := attributes["margin"].(types.Float64)
	if !harmSet || !marginSet || harm.IsNull() || harm.IsUnknown() || margin.IsUnknown() {
		return
	}

	least := float64(lineCanaryMargin)
	if !margin.IsNull() {
		least = margin.ValueFloat64()
	}

	if harm.ValueFloat64() < least {
		resp.Diagnostics.AddAttributeError(
			req.Path.AtName("harm_margin"),
			"Canary Harm Margin Below Its Margin",
			fmt.Sprintf("The harm margin, %g, must be at least `margin`, %g.", harm.ValueFloat64(), least),
		)
	}
}

// lineKeptFiling plans a file left out as the line's own: the one in state, or, with none there, Spotlight's answer.
type lineKeptFiling struct{}

func (lineKeptFiling) Description(_ context.Context) string {
	return "Keeps the line's filing when file is left out."
}

func (v lineKeptFiling) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (lineKeptFiling) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.PlanValue.IsUnknown() && !req.ConfigValue.IsUnknown() && !req.StateValue.IsNull() && !req.StateValue.IsUnknown() {
		resp.PlanValue = req.StateValue
	}
}

// lineHarmMarginPlan plans a harm margin left out as Spotlight sizes it: the larger of 0.1 and the canary's margin.
type lineHarmMarginPlan struct{}

func (lineHarmMarginPlan) Description(_ context.Context) string {
	return "Left out, the larger of 0.1 and the canary's margin."
}

func (v lineHarmMarginPlan) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (lineHarmMarginPlan) PlanModifyFloat64(ctx context.Context, req planmodifier.Float64Request, resp *planmodifier.Float64Response) {
	if !req.ConfigValue.IsNull() {
		return
	}

	var margin types.Float64
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, req.Path.ParentPath().AtName("margin"), &margin)...)
	if resp.Diagnostics.HasError() || margin.IsNull() || margin.IsUnknown() {
		return
	}

	resp.PlanValue = float64AsWritten(max(lineCanaryHarmMargin, margin.ValueFloat64()))
}

type lineSearchLimits struct{}

func (lineSearchLimits) Description(_ context.Context) string {
	return "The ceiling of one search is at most the monthly ceiling, or the least one Spotlight sizes, and at most a written canary monthly ceiling, and the cooldown is at most the period."
}

func (v lineSearchLimits) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (lineSearchLimits) ValidateObject(_ context.Context, req validator.ObjectRequest, resp *validator.ObjectResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	attributes := req.ConfigValue.Attributes()
	ceiling, ceilingSet := attributes["ceiling"].(types.Float64)
	monthly, monthlySet := attributes["monthly_ceiling"].(types.Float64)
	canary, canarySet := attributes["canary_monthly_ceiling"].(types.Float64)
	if !ceilingSet || !monthlySet || !canarySet || ceiling.IsUnknown() || monthly.IsUnknown() || canary.IsUnknown() {
		return
	}

	// A ceiling left out is sized within the month, so only a written one must fit it.
	if !ceiling.IsNull() {
		perSearch, perMonth := ceiling.ValueFloat64(), float64(lineSearchSizedMonthlyCeiling)
		if !monthly.IsNull() {
			perMonth = monthly.ValueFloat64()
		}
		if perSearch > perMonth {
			most := fmt.Sprintf("`monthly_ceiling`, %g", perMonth)
			if monthly.IsNull() {
				most = fmt.Sprintf("%g, the least `monthly_ceiling` Spotlight sizes", perMonth)
			}
			resp.Diagnostics.AddAttributeError(
				req.Path.AtName("ceiling"),
				"Search Ceiling Above The Monthly Ceiling",
				fmt.Sprintf("The ceiling of one search, %g, must be at most %s.", perSearch, most),
			)
		} else if !canary.IsNull() && perSearch > canary.ValueFloat64() {
			resp.Diagnostics.AddAttributeError(
				req.Path.AtName("ceiling"),
				"Search Ceiling Above The Canary Monthly Ceiling",
				fmt.Sprintf("The ceiling of one search, %g, must be at most `canary_monthly_ceiling`, %g.", perSearch, canary.ValueFloat64()),
			)
		}
	}

	period := lineWrittenOr(attributes["period"], lineSearchPeriod)
	cooldown := lineWrittenOr(attributes["cooldown"], lineSearchCooldown)
	periodMinutes, periodRead := lineMinutes(period)
	cooldownMinutes, cooldownRead := lineMinutes(cooldown)
	if periodRead && cooldownRead && periodMinutes >= lineShortestDuration && cooldownMinutes > periodMinutes {
		resp.Diagnostics.AddAttributeError(
			req.Path.AtName("cooldown"),
			"Search Cooldown Longer Than The Period",
			fmt.Sprintf("The cooldown, %s, must be at most `period`, %s.", cooldown, period),
		)
	}
}

func lineWrittenOr(value attr.Value, fallback string) string {
	written, ok := value.(types.String)
	if !ok || written.IsNull() || written.IsUnknown() {
		return fallback
	}

	return written.ValueString()
}

type lineAboveZero struct {
	most float64
}

func (v lineAboveZero) Description(_ context.Context) string {
	return fmt.Sprintf("must be greater than 0 and at most %g", v.most)
}

func (v lineAboveZero) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v lineAboveZero) ValidateFloat64(ctx context.Context, req validator.Float64Request, resp *validator.Float64Response) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	if value := req.ConfigValue.ValueFloat64(); value <= 0 || value > v.most {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Attribute Value",
			fmt.Sprintf("%s %s, got: %g", req.Path, v.Description(ctx), value))
	}
}

func lineSchema() schema.Schema {
	return schema.Schema{
		MarkdownDescription: "A line: the stations a team's tasks move along, in order, and how they move. Import it as `<workspace id>/<team key>/<key>`.",
		Attributes: map[string]schema.Attribute{
			"id":      idAttribute("line"),
			"version": versionAttribute("line"),
			"address": addressAttribute("core/delivery"),
			"team_id": ownerAttribute("team", "line"),
			"key":     immutableAttribute("Names the line within its team.", "line"),
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "What the line is called.",
			},
			"role":    lineOptional("The role the line plays for its team, as in `delivery` or `review`. A role names one line."),
			"runners": stringSetAttribute("Where the line's work runs: the labels of a runner pool or trust, any of which a runner must answer to. A station's own `runners` replace it. Anywhere when left out."),
			"working_copies": workingCopyStoreAttribute("Where the working copies of the line's tasks live. Every station run of the line goes only to a pool or trust that keeps working copies in this store; a replay goes to the store its archive is in. " +
				"Left out, the line keeps them where the `working_copies` of `spotlight_workspace_runners` names, or as archives in Spotlight's own storage when that names none. " +
				"Spotlight warns when no pool or trust in the workspace keeps the store. " +
				"A change of store starts the line's running tasks afresh in the new store; their committed work stays on their branches."),
			"warm_sandboxes": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(0),
				Validators:          []validator.Int64{int64validator.Between(0, lineMostWarmSandboxes)},
				MarkdownDescription: "How many warm sandboxes a host keeps ready for the line: its repositories cloned at the default branch and set up, so that a task's first run starts with no setup. A whole number from 0 to 5. 0 when left out.",
			},
			"default_assignee": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
				MarkdownDescription: "The email of the team member who gets a task that opens on this line without a person, such as a task an integration opens. Spotlight assigns the person the event names first. With no such member, the task opens with no assignee.",
			},
			"default_agent": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
				MarkdownDescription: "The key of the agent that looks after each new task of this line that no other agent looks after, as in `juno`. It gets the questions, failures and failing checks of such a task before people do, and says what it thinks of approval and connection requests, which people get at once. Each of these can start a run that counts against its `monthly_ceiling`. If the team has no such agent, people get everything at once. When left out, the line has no default agent, also if one was chosen in the app. Write the key as text if the `tasks` block of the agent names this line, because two references to each other are a cycle.",
			},
		},
		Blocks: map[string]schema.Block{
			"repository": schema.SetNestedBlock{
				MarkdownDescription: "A repository the line works on. Spotlight stores them sorted by name, so they are a set. The repositories of a line name at most one `image`.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "The repository, named `owner/name`.",
						},
						"image": lineOptional("The runner image every station of this line runs in, built FROM `ghcr.io/usespotlightai/spotlight-runner`; unset runs on the host's default image."),
						"setup": lineCommand("Runs in the checkout as the agent before each run's agent starts, and before a change stack check wherever a layer changes a lockfile. Every repository says it when a station has a `check` and `diffs`. A shell command or script of one or more lines, at most 65536 characters."),
					},
				},
			},
			"station": schema.ListNestedBlock{
				MarkdownDescription: "A station along the line, in order. A line has at least one.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"key": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "Names the station within the line.",
						},
						"name": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "What the station is called on the board.",
						},
						"kind": schema.StringAttribute{
							Optional:            true,
							Computed:            true,
							Default:             stringdefault.StaticString("work"),
							MarkdownDescription: "`backlog`, `work` or `completed`.",
						},
						"color": schema.StringAttribute{
							Optional:            true,
							Computed:            true,
							MarkdownDescription: "A six digit hex colour, as in `#6d78d5`. Spotlight picks one when it is left out.",
						},
						"description": lineOptional("What the station is for."),
						"harness":     lineOptional("The agent harness that works tasks here, as in `claude-code`."),
						"model":       lineOptional("The model the harness uses."),
						"effort":      lineEffort(),
						"profile":     lineOptional("The harness profile the station's agent runs with, by key, as in `careful`."),
						"prompt":      lineOptional("The instructions for the agent, usually read with `file()`."),
						"check":       lineCommand("A command that must pass before a task moves on, as in `npm test`. A shell command or script of one or more lines, at most 65536 characters."),
						"diffs":       lineDerived("Whether Spotlight generates a change stack from the diff of each run of the station."),
						"decisions":   lineDerived("Whether the station records the agent's decisions for review."),
						"memories":    lineDerived("Whether the station drafts proposed team memories from each run it completes, for people to approve."),
						"tools":       stringListAttribute("The tools the station enables for its agent, as in `linear.comment`."),
						"skills":      stringListAttribute("The skills the station enables for its agent, by key."),
						"runners":     stringSetAttribute("Where the station's work runs, in place of the line's `runners`: the labels of a runner pool or trust, any of which a runner must answer to. The line's apply when left out."),
						"passes_to":   stringSetAttribute("The stations a task here may move on to, by key."),
						"ends":        lineFlag("Whether a task that arrives at the station is finished.", false),
					},
					Blocks: map[string]schema.Block{
						"judge": schema.SingleNestedBlock{
							MarkdownDescription: "Extra criteria for the judge. Every replay is already judged on whether it does what the accepted change did. A judge sets `claims`.",
							Validators: []validator.Object{
								objectvalidator.AlsoRequires(path.MatchRelative().AtName("claims")),
							},
							Attributes: map[string]schema.Attribute{
								"claims": schema.ListAttribute{
									Optional:    true,
									ElementType: types.StringType,
									Validators: []validator.List{
										listvalidator.SizeBetween(1, 20),
										listvalidator.ValueStringsAre(stringvalidator.LengthBetween(1, 500)),
									},
									MarkdownDescription: "Checkable claims the judge answers yes or no about each replay, from 1 to 20, each at most 500 characters. A replay passes the claims when it meets every claim in `must_hold` and the share of the other claims met is at least `pass_threshold`.",
								},
								"pass_threshold": schema.Float64Attribute{
									Optional:            true,
									Computed:            true,
									Validators:          []validator.Float64{lineAboveZero{most: lineAllClaims}},
									Default:             float64default.StaticFloat64(lineAllClaims),
									MarkdownDescription: "Share of claims a replay must meet to pass, above 0 and at most 1. 1 means every claim. 1 when left out. Read on the claims that are not in `must_hold`.",
								},
								"must_hold": schema.SetAttribute{
									Optional:    true,
									Computed:    true,
									ElementType: types.StringType,
									Default:     setdefault.StaticValue(stringSet(nil)),
									Validators: []validator.Set{
										setvalidator.SizeAtMost(20),
										setvalidator.ValueStringsAre(stringvalidator.LengthBetween(1, 500)),
									},
									MarkdownDescription: "Claims a replay must meet whatever `pass_threshold` says, each written exactly as one of `claims`: a replay that fails one fails. Use it for a deal-breaker, such as what people send work back for. None when left out.",
								},
							},
						},
						"alert": schema.ListNestedBlock{
							MarkdownDescription: "Warns when a measure of the station's runs moves past a threshold. An alert sets exactly one of `rises_by`, `above`, `falls_by` and `below`. For a rate, amounts are shares from 0 to 1, so 0.2 is 20 percentage points; for `cost_per_run`, they are amounts in the workspace's currency.",
							NestedObject: schema.NestedBlockObject{
								Attributes: map[string]schema.Attribute{
									"measure": schema.StringAttribute{
										Required:            true,
										Validators:          []validator.String{stringvalidator.OneOf(lineMeasures...)},
										MarkdownDescription: "What is watched: `" + strings.Join(lineMeasures, "`, `") + "`.",
									},
									"rises_by": lineThreshold(
										"Alerts when the measure over the last `over` runs is this much higher than over the `over` runs before. For a rate, a share above 0 and at most 1; for `cost_per_run`, an amount above 0.",
										float64validator.ExactlyOneOf(
											path.MatchRelative().AtParent().AtName("above"),
											path.MatchRelative().AtParent().AtName("falls_by"),
											path.MatchRelative().AtParent().AtName("below"),
										),
									),
									"above": lineThreshold("Alerts when the measure across the last `over` runs is higher than this. For a rate, a share from 0 to 1; for `cost_per_run`, an amount of 0 or more."),
									"falls_by": lineThreshold(
										"Alerts when the measure over the last `over` runs is this much lower than over the `over` runs before. For a rate, a share above 0 and at most 1; for `cost_per_run`, an amount above 0.",
									),
									"below": lineThreshold("Alerts when the measure across the last `over` runs is lower than this. For a rate, a share from 0 to 1; for `cost_per_run`, an amount of 0 or more."),
									"over": schema.Int64Attribute{
										Required:            true,
										Validators:          []validator.Int64{int64validator.AtLeast(1)},
										MarkdownDescription: "How many runs are compared, at least 1.",
									},
								},
							},
						},
						"search": schema.SingleNestedBlock{
							MarkdownDescription: "How Spotlight searches for a better config of this work station on its own, in place of the line's `search`. What it leaves out comes from the line's `search`. When `agent`, `iterations`, `repeats` or `objective` is left out, Spotlight picks it.",
							Attributes: map[string]schema.Attribute{
								"enabled": schema.BoolAttribute{
									Optional:            true,
									MarkdownDescription: "Whether Spotlight searches this station on its own.",
								},
								"ceiling": schema.Float64Attribute{
									Optional:            true,
									Validators:          []validator.Float64{lineAboveZero{most: lineMostCeiling}},
									MarkdownDescription: "The most one search of this station may spend, in the line's `currency`, above 0 and at most the line's `monthly_ceiling` (150 while Spotlight sizes it) and 1,000.",
								},
								"period": schema.StringAttribute{
									Optional:            true,
									Validators:          []validator.String{lineDuration{}},
									MarkdownDescription: "The longest time between two scheduled searches of this station, as in `12h` or `7d`, from 1h to 365d.",
								},
								"on_alert": schema.BoolAttribute{
									Optional:            true,
									MarkdownDescription: "Whether an alert that goes off on this station starts a search.",
								},
								"cooldown": schema.StringAttribute{
									Optional:            true,
									Validators:          []validator.String{lineDuration{}},
									MarkdownDescription: "The shortest time between two automatic searches of this station, as in `12h` or `3d`, from 1h to 365d.",
								},
								"iterations": schema.Int64Attribute{
									Optional:            true,
									Validators:          []validator.Int64{int64validator.Between(1, lineMostSearchIterations)},
									MarkdownDescription: "How many iterations one search runs, from 1 to 10.",
								},
								"repeats": schema.Int64Attribute{
									Optional:            true,
									Validators:          []validator.Int64{int64validator.Between(1, lineMostSearchRepeats)},
									MarkdownDescription: "How many times a search replays each task, from 1 to 5.",
								},
								"objective": schema.StringAttribute{
									Optional:            true,
									Validators:          []validator.String{stringvalidator.OneOf(lineSearchObjectives...)},
									MarkdownDescription: "What a search improves: `success` or `cost`. The station's health decides when left out.",
								},
								"requests_per_day": schema.Int64Attribute{
									Optional:            true,
									Validators:          []validator.Int64{int64validator.Between(1, lineMostSearchRequestsPerDay)},
									MarkdownDescription: "How many requested tests of a change to this station Spotlight takes in one UTC day, from 1 to 20.",
								},
							},
							Blocks: map[string]schema.Block{
								"agent": schema.SingleNestedBlock{
									MarkdownDescription: "The agent that proposes candidate configs. An agent sets `harness`.",
									Validators: []validator.Object{
										objectvalidator.AlsoRequires(path.MatchRelative().AtName("harness")),
									},
									Attributes: map[string]schema.Attribute{
										"harness": lineOptional("The agent harness, as in `claude-code`."),
										"model":   lineOptional("The model the harness uses."),
										"effort":  lineEffort(),
									},
								},
							},
						},
					},
				},
			},
			"reaction": schema.SetNestedBlock{
				MarkdownDescription: "Moves a task when something happens, as when a pull request's checks fail.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"happening": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "What happens, named source first, as in `github.checks.failed`.",
						},
						"from": lineOptional("The station the task must be at, by key; any station when left out."),
						"to": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "The station the task moves to, by key.",
						},
					},
				},
			},
			"reviews": schema.SingleNestedBlock{
				MarkdownDescription: "Which pull requests the line reviews, for a line whose role is `review`.",
				Attributes: map[string]schema.Attribute{
					"start": schema.StringAttribute{
						Optional:            true,
						Computed:            true,
						Default:             stringdefault.StaticString("mentioned"),
						MarkdownDescription: "`opened`, to review every pull request as it opens, or `mentioned`, to review one when Spotlight is mentioned on it.",
					},
					"mention": schema.StringAttribute{
						Optional:            true,
						Computed:            true,
						Default:             stringdefault.StaticString("@spotlight"),
						MarkdownDescription: "The handle that requests a review.",
					},
					"label": schema.StringAttribute{
						Optional:            true,
						Computed:            true,
						Default:             stringdefault.StaticString("spotlight"),
						MarkdownDescription: "The pull request label that requests a review, whatever `start` says. Matched without regard to case. GitHub labels are at most 50 characters.",
						Validators:          []validator.String{stringvalidator.LengthBetween(1, 50)},
					},
				},
				Blocks: map[string]schema.Block{
					"skip": schema.SingleNestedBlock{
						MarkdownDescription: "Pull requests not to review.",
						Attributes: map[string]schema.Attribute{
							"spotlight": lineFlag("Skip pull requests Spotlight opened.", true),
							"drafts":    lineFlag("Skip draft pull requests.", true),
							"authors":   stringSetAttribute("Skip pull requests by these GitHub logins, in lower case, as in `dependabot[bot]`. Spotlight stores them sorted and each once, so they are a set."),
						},
					},
				},
			},
			"replay_check": schema.SingleNestedBlock{
				MarkdownDescription: "When a planned change to the line passes `spotlight replay check`, which replays the changed station's replay set under the change and compares it with the live config. When left out, the line uses the defaults below.",
				Attributes: map[string]schema.Attribute{
					"max_regressions": schema.Int64Attribute{
						Optional:            true,
						Validators:          []validator.Int64{int64validator.AtLeast(0)},
						MarkdownDescription: "How many tasks a planned change may regress on and still pass, a whole number from 0. When left out, Spotlight allows as many as the station's replay noise would flag.",
					},
					"ceiling": schema.Float64Attribute{
						Optional:            true,
						Validators:          []validator.Float64{lineAboveZero{most: lineMostCeiling}},
						MarkdownDescription: "The most one check's or calibration's replay may spend, judging included, in `currency`, above 0 and at most 1,000. Sized from each one's plan when left out.",
					},
					"currency": schema.StringAttribute{
						Optional:            true,
						Computed:            true,
						Default:             stringdefault.StaticString("USD"),
						Validators:          []validator.String{stringvalidator.RegexMatches(lineCurrency, "must be a three-letter currency in upper case, as in USD")},
						MarkdownDescription: "The three-letter currency the ceiling is counted in, in upper case, as in `EUR`. `USD` when left out.",
					},
					"min_gain": schema.Float64Attribute{
						Optional:            true,
						Computed:            true,
						Default:             float64Default(0.05),
						Validators:          []validator.Float64{lineAboveZero{most: 1}},
						MarkdownDescription: "The smallest change in success rate worth acting on, above 0 and at most 1. Gains smaller than this, or inside the replays' confidence interval, read as within noise. 0.05 when left out.",
					},
				},
			},
			"search": schema.SingleNestedBlock{
				MarkdownDescription: "How Spotlight searches for better configs of the line's work stations on its own, and how much it may spend. Every work station is searched when left out. A station's own `search` changes it for that station.",
				Validators:          []validator.Object{lineSearchLimits{}},
				Attributes: map[string]schema.Attribute{
					"enabled": lineFlag("Whether Spotlight searches the line's work stations on its own. `true` when left out.", true),
					"monthly_ceiling": schema.Float64Attribute{
						Optional:            true,
						Validators:          []validator.Float64{float64validator.AtLeast(0), float64validator.NoneOf(0)},
						MarkdownDescription: "The most the line's replay searches may spend in one calendar month, in `currency`, above 0, counting what judging their runs costs. When left out, Spotlight sizes it from what the line's task runs cost over the last 30 days: a fifth of that, at least 150 and at most 1,000. Spotlight tells the team once a month when its searches committed four fifths of it.",
					},
					"canary_monthly_ceiling": schema.Float64Attribute{
						Optional:            true,
						Validators:          []validator.Float64{float64validator.AtLeast(0), float64validator.NoneOf(0)},
						MarkdownDescription: "The most the line may spend in one calendar month, in `currency`, above 0, on changes proposed for a canary when no replay can prove a fix, and on what its canaries cost over the live config. It is apart from `monthly_ceiling`, so a spent month of searches still lets canaries be proposed. When left out, Spotlight sizes it to what the line's canary proposals and canaries need, up to the line's monthly search ceiling.",
					},
					"currency": schema.StringAttribute{
						Optional:            true,
						Computed:            true,
						Default:             stringdefault.StaticString("USD"),
						Validators:          []validator.String{stringvalidator.RegexMatches(lineCurrency, "must be a three-letter currency in upper case, as in USD")},
						MarkdownDescription: "The three-letter currency the ceilings are counted in, in upper case, as in `EUR`. `USD` when left out.",
					},
					"ceiling": schema.Float64Attribute{
						Optional:            true,
						Validators:          []validator.Float64{lineAboveZero{most: lineMostCeiling}},
						MarkdownDescription: "The most one search may spend, judging included, in `currency`, above 0 and at most `monthly_ceiling` (150 while Spotlight sizes it) and 1,000. Sized from each search's plan, within the month, when left out.",
					},
					"period":   lineDurationAttribute("The longest time between two scheduled searches of a station, as in `12h` or `7d`, from 1h to 365d. `7d` when left out.", lineSearchPeriod),
					"on_alert": lineFlag("Whether an alert that goes off on a station starts a search. `true` when left out.", true),
					"cooldown": lineDurationAttribute("The shortest time between two automatic searches of a station, as in `12h` or `3d`, from 1h to 365d, and at most `period`. `3d` when left out.", lineSearchCooldown),
					"requests_per_day": schema.Int64Attribute{
						Optional:            true,
						Computed:            true,
						Default:             int64default.StaticInt64(lineSearchRequestsPerDay),
						Validators:          []validator.Int64{int64validator.Between(1, lineMostSearchRequestsPerDay)},
						MarkdownDescription: "How many requested tests of a station change Spotlight takes for each station in one UTC day, from 1 to 20. The count resets at 00:00 UTC. 3 when left out.",
					},
					"catastrophe_margin": schema.Float64Attribute{
						Optional:            true,
						Computed:            true,
						Default:             float64Default(lineSearchCatastropheMargin),
						Validators:          []validator.Float64{lineAboveZero{most: 1}},
						MarkdownDescription: "The most a searched candidate's success may plausibly drop on the station's control tasks before Spotlight declines it, as a share of tasks, above 0 and at most 1. 0.25 when left out.",
					},
					"gate_tasks": schema.Int64Attribute{
						Optional:            true,
						Computed:            true,
						Default:             int64default.StaticInt64(lineSearchGateTasks),
						Validators:          []validator.Int64{int64validator.Between(1, lineMostSearchGateTasks)},
						MarkdownDescription: "How many new tasks a pattern must show on, after a search for it found candidates, before the search proves them on those tasks, which no proposer saw. A whole number from 1 to 30. 6 when left out.",
					},
					"gate_wait_days": schema.Int64Attribute{
						Optional:            true,
						Computed:            true,
						Default:             int64default.StaticInt64(lineSearchGateWaitDays),
						Validators:          []validator.Int64{int64validator.Between(1, lineMostSearchGateWaitDays)},
						MarkdownDescription: "The most days a pattern search waits for its `gate_tasks`, holding no slot and spending nothing, before it ends inconclusive. A pattern too rare to show on them in time goes to a canary instead. From 1 to 90. 21 when left out.",
					},
				},
			},
			"maintenance": schema.SingleNestedBlock{
				MarkdownDescription: "How Spotlight turns repeated corrections on the line's runs into maintenance tasks. A pattern of corrections surfaces for people to file as a task, or is filed on its own when `file` is `automatic`. When left out, maintenance is on with the defaults at every work station, and a pattern of a station's config goes to a search of that station. `station` narrows where code fixes go as tasks.",
				Attributes: map[string]schema.Attribute{
					"enabled": lineFlag("Whether patterns of corrections surface on the line. `true` when left out.", true),
					"station": schema.StringAttribute{
						Optional:            true,
						Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
						MarkdownDescription: "The work station that takes maintenance tasks, by key. The line's one work station when left out on a line with one. On a line with more than one, code fixes aren't filed until this names one, because the first is often a planner or triage.",
					},
					"max_open": schema.Int64Attribute{
						Optional:            true,
						Computed:            true,
						Default:             int64default.StaticInt64(lineMaintenanceOpen),
						Validators:          []validator.Int64{int64validator.Between(1, lineMostMaintenanceOpen)},
						MarkdownDescription: "How many maintenance tasks may be open on the line at one time, a whole number from 1 to 20. When all are open, the next patterns wait. Station searches have their own count, `search_max_open`. 2 when left out.",
					},
					"search_max_open": schema.Int64Attribute{
						Optional:            true,
						Computed:            true,
						Default:             int64default.StaticInt64(lineMaintenanceSearchOpen),
						Validators:          []validator.Int64{int64validator.Between(1, lineMostMaintenanceOpen)},
						MarkdownDescription: "How many station searches the line may have asked for on its own at one time, a whole number from 1 to 20. 1 when left out.",
					},
					"file": schema.StringAttribute{
						Optional:            true,
						Computed:            true,
						PlanModifiers:       []planmodifier.String{lineKeptFiling{}},
						Validators:          []validator.String{stringvalidator.OneOf(lineMaintenanceFilings...)},
						MarkdownDescription: "How a pattern becomes a task: `ask`, when a person files it, or `automatic`, when Spotlight files it as soon as it is ready. When left out, a new line files `automatic`, and a line keeps the setting it has; a line made before Spotlight filed by itself keeps `ask`.",
					},
					"search": schema.StringAttribute{
						Optional:            true,
						Computed:            true,
						Default:             stringdefault.StaticString(lineMaintenanceSearch),
						Validators:          []validator.String{stringvalidator.OneOf(lineMaintenanceFilings...)},
						MarkdownDescription: "How a pattern about a station's config goes to a station search when `file` is `automatic`: `automatic`, when Spotlight asks for the search itself, or `ask`, when a person does. `automatic` when left out.",
					},
				},
				Blocks: map[string]schema.Block{
					"canary": schema.SingleNestedBlock{
						MarkdownDescription: "How the line tries a station config that people approved on a share of the station's live tasks before the config merges. Left out, the canary is on with the defaults.",
						Validators:          []validator.Object{lineCanaryHarm{}},
						Attributes: map[string]schema.Attribute{
							"enabled": lineFlag("Whether approved station configs run as a canary before they merge. `true` when left out.", true),
							"share": schema.Float64Attribute{
								Optional:            true,
								Computed:            true,
								Default:             float64Default(lineCanaryShare),
								Validators:          []validator.Float64{float64validator.Between(lineCanaryLeastShare, lineCanaryMostShare)},
								MarkdownDescription: "The share of the station's live tasks that run the candidate config, from 0.2 to 0.5. 0.3 when left out.",
							},
							"window": lineDurationAttribute("How long the canary runs at most, as in `7d` or `14d`, from 1h to 365d. `14d` when left out.", lineCanaryWindow),
							"margin": schema.Float64Attribute{
								Optional:            true,
								Computed:            true,
								Default:             float64Default(lineCanaryMargin),
								Validators:          []validator.Float64{lineAboveZero{most: lineCanaryMostMargin}},
								MarkdownDescription: "How much worse than the live config the candidate may do and still pass, as a share of tasks, above 0 and at most 0.25. 0.05 when left out.",
							},
							"harm_margin": schema.Float64Attribute{
								Optional:            true,
								Computed:            true,
								Validators:          []validator.Float64{lineAboveZero{most: lineCanaryMostMargin}},
								PlanModifiers:       []planmodifier.Float64{lineHarmMarginPlan{}},
								MarkdownDescription: "The widest margin a canary aimed at a pattern may bound its quality guards to, at least `margin` and at most 0.25; Spotlight sizes it to the station's volume. The larger of 0.1 and `margin` when left out.",
							},
							"on_pass": schema.StringAttribute{
								Optional:            true,
								Computed:            true,
								Default:             stringdefault.StaticString(lineCanaryOnPass),
								Validators:          []validator.String{stringvalidator.OneOf(lineCanaryPasses...)},
								MarkdownDescription: "What Spotlight does when the canary passes: `suggest`, when it asks people to merge the config, or `merge`, when it merges it. `suggest` when left out.",
							},
						},
					},
				},
			},
			"source": schema.SingleNestedBlock{
				MarkdownDescription: "Where the line's Terraform lives, which Spotlight opens pull requests against when it finds a better station config. A source sets `repository` and `path`.",
				Validators: []validator.Object{
					objectvalidator.AlsoRequires(
						path.MatchRelative().AtName("repository"),
						path.MatchRelative().AtName("path"),
					),
				},
				Attributes: map[string]schema.Attribute{
					"repository": schema.StringAttribute{
						Optional:            true,
						Validators:          []validator.String{stringvalidator.RegexMatches(lineSourceRepository, "must be a GitHub repository named owner/name")},
						MarkdownDescription: "The GitHub repository that contains the line's Terraform, named `owner/name`.",
					},
					"path": schema.StringAttribute{
						Optional: true,
						Validators: []validator.String{
							stringvalidator.LengthBetween(1, 1024),
							stringvalidator.RegexMatches(lineSourcePath, "must be a Terraform file ending in .tf, from the root of the repository, with forward slashes, no leading slash and no empty, . or .. parts"),
						},
						MarkdownDescription: "The Terraform file in it that contains the line, from the repository root, as in `teams/core/delivery.tf`.",
					},
				},
			},
		},
	}
}

func (r *LineResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema("line")
}

func (r *LineResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientOf(req.ProviderData, &resp.Diagnostics)
}

// ValidateConfig checks that maintenance names a work station of the line, when it names one.
func (r *LineResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var maintenance types.Object
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("maintenance"), &maintenance)...)
	if maintenance.IsNull() || maintenance.IsUnknown() {
		return
	}

	named, _ := maintenance.Attributes()["station"].(types.String)
	if named.IsUnknown() || named.IsNull() {
		return
	}

	var stations types.List
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("station"), &stations)...)
	if stations.IsUnknown() {
		return
	}

	working := []string{}
	for _, element := range stations.Elements() {
		station, ok := element.(types.Object)
		if !ok || station.IsUnknown() {
			return
		}

		key, _ := station.Attributes()["key"].(types.String)
		kind, _ := station.Attributes()["kind"].(types.String)
		if key.IsUnknown() || kind.IsUnknown() {
			return
		}

		if kind.IsNull() || kind.ValueString() == "work" {
			working = append(working, key.ValueString())
		}
	}

	if !slices.Contains(working, named.ValueString()) {
		resp.Diagnostics.AddAttributeError(path.Root("maintenance").AtName("station"), "Maintenance Station Is Not A Work Station",
			fmt.Sprintf("station: names %s, which is not a work station of the line. Name one of: %s.", named.ValueString(), strings.Join(working, ", ")))
	}
}

func (r *LineResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan LineResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in, diags := lineInput(plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	line, err := r.client.CreateLine(ctx, plan.TeamID.ValueString(), in)
	if err != nil {
		addAPIError(&resp.Diagnostics, "Could not create the line", err, lineFields, client.ScopeConfigure)
		return
	}

	addAPIWarnings(&resp.Diagnostics, "line", line.Warnings, lineFields)
	resp.Diagnostics.Append(resp.State.Set(ctx, lineModel(line, &plan))...)
	resp.Diagnostics.Append(setIdentity(ctx, resp.Identity, line.ID)...)
	resp.Diagnostics.Append(rememberAnswer(ctx, resp.Private, lineSettable(line))...)
}

func (r *LineResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state LineResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	line, err := r.client.ReadLine(ctx, state.ID.ValueString())
	if client.IsNotFound(err) {
		removed(ctx, resp, state.ID.ValueString())
		return
	}
	if err != nil {
		addAPIError(&resp.Diagnostics, "Could not read the line", err, lineFields, client.ScopeRead)
		return
	}

	prior := &state
	if !answerUnchanged(ctx, req.Private, lineSettable(line)) {
		prior = nil
	}

	model := lineModel(line, prior)
	lineKeptCanary(&model, state)
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
	resp.Diagnostics.Append(setIdentity(ctx, resp.Identity, line.ID)...)
	resp.Diagnostics.Append(rememberAnswer(ctx, resp.Private, lineSettable(line))...)
}

func (r *LineResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state LineResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in, diags := lineInput(plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	line, err := r.client.UpdateLine(ctx, state.ID.ValueString(), state.Version.ValueInt64(), in)
	if err != nil {
		addAPIError(&resp.Diagnostics, "Could not update the line", err, lineFields, client.ScopeConfigure)
		return
	}

	addAPIWarnings(&resp.Diagnostics, "line", line.Warnings, lineFields)
	resp.Diagnostics.Append(resp.State.Set(ctx, lineModel(line, &plan))...)
	resp.Diagnostics.Append(setIdentity(ctx, resp.Identity, line.ID)...)
	resp.Diagnostics.Append(rememberAnswer(ctx, resp.Private, lineSettable(line))...)
}

func (r *LineResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state LineResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteLine(ctx, state.ID.ValueString(), state.Version.ValueInt64())
	if err != nil && !client.IsNotFound(err) {
		addAPIError(&resp.Diagnostics, "Could not delete the line", err, lineFields, client.ScopeConfigure)
	}
}

func (r *LineResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	target, ok := importTargetOf(ctx, req, &resp.Diagnostics, "<workspace id>/core/delivery")
	if !ok {
		return
	}

	var line client.Line
	var err error
	if target.byID() {
		line, err = r.client.ReadLine(ctx, target.id)
	} else {
		line, err = r.client.ImportLine(ctx, target.workspaceID, target.address)
	}
	if err != nil {
		addAPIError(&resp.Diagnostics, "Could not import the line at "+target.String(), err, fieldpath.Locator{}, client.ScopeRead)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, lineModel(line, nil))...)
	resp.Diagnostics.Append(setIdentity(ctx, resp.Identity, line.ID)...)
	resp.Diagnostics.Append(rememberAnswer(ctx, resp.Private, lineSettable(line))...)
}

func lineSettable(line client.Line) any {
	return line.Definition
}
