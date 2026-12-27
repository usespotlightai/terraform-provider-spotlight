package client

import "time"

// Definition is a resource's definition as the API writes and reads it,
// with camelCase field names.
type Definition = map[string]any

// FieldError identifies an attribute of a request and tells what is wrong
// with it.
type FieldError struct {
	Path     string
	Message  string
	Severity string
}

// Meta contains the fields that every resource has in addition to its own
// fields.
type Meta struct {
	ID       string
	Version  int64
	Address  string
	Warnings []FieldError
}

// Workspace is a workspace resource.
type Workspace struct {
	Meta
	Name          string
	Slug          string
	OutboundHosts []string
}

// WorkspaceInput is the input to write a workspace.
type WorkspaceInput struct {
	Name          string   `json:"name"`
	Slug          string   `json:"slug"`
	OutboundHosts []string `json:"outboundHosts"`
}

// Team is a team resource.
type Team struct {
	Meta
	WorkspaceID string
	Key         string
	Name        string
}

// TeamInput is the input to write a team.
type TeamInput struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// Line is a line resource.
type Line struct {
	Meta
	TeamID     string
	Key        string
	Definition Definition
}

// Skill is a skill resource.
type Skill struct {
	Meta
	TeamID      string
	Key         string
	Files       map[string]string
	Description string
	Secrets     []SkillSecret
	Tools       []string
}

// SkillSecret is a secret that the SKILL.md of a skill requires.
type SkillSecret struct {
	Name        string
	Description string
}

// SkillInput is the input to write a skill.
type SkillInput struct {
	Key   string            `json:"key"`
	Files map[string]string `json:"files"`
}

// MemorySet is a memory set resource: the memories of a team, of a line or of
// a station of a line, one markdown file each.
type MemorySet struct {
	Meta
	TeamID   string
	Writable bool
	MemorySetInput
}

// MemorySetInput is the input to write or check a memory set. Line and
// Station are keys. Nil Line means the whole team, and nil Station means the
// whole line.
type MemorySetInput struct {
	Line    *string           `json:"line"`
	Station *string           `json:"station"`
	Source  *MemorySetSource  `json:"source"`
	Files   map[string]string `json:"files"`
}

// MemorySetSource is the folder in a repository that the files of a memory set
// come from.
type MemorySetSource struct {
	Repository string `json:"repository"`
	Path       string `json:"path"`
}

// MemorySetCheck is what an apply of a memory set refuses and what it warns
// about.
type MemorySetCheck struct {
	Problems []FieldError
	Warnings []FieldError
}

// TeamJudge is the replay judge of a team: the harness, profile, model and
// effort that every judging session of the team runs on.
type TeamJudge struct {
	Meta
	TeamID string
	TeamJudgeInput
}

// TeamJudgeInput is the input to write a team judge. Profile is the key of a
// harness profile of the same team.
type TeamJudgeInput struct {
	Harness string `json:"harness"`
	Profile string `json:"profile"`
	Model   string `json:"model"`
	Effort  string `json:"effort"`
}

// Integration is an integration resource. Tools maps the name of each tool
// in the integration to the name that stations and hooks use, for example
// grafana.search. A tool can be hand-written or come from the API spec of the
// integration.
type Integration struct {
	Meta
	TeamID      string
	Integration string
	Definition  Definition
	Tools       map[string]string
	Spec        *Spec
}

// Spec is the API spec that the tools of an integration come from, as
// Spotlight last read it.
type Spec struct {
	Kind    string
	Hash    *string
	ReadAt  time.Time
	Problem *string
	Tools   int64
}

// Hook is a hook of a team. It contains the steps that Spotlight does when
// an event matches.
type Hook struct {
	Meta
	TeamID string
	HookInput
}

// HookInput is the input to write a hook. Each step is the JSON that the
// configuration contains, because a step can send any JSON to its tool or
// send any JSON. The client sends Signing.Secret only when the hook must
// sign with a new secret. The API never returns it.
type HookInput struct {
	Key            string            `json:"key"`
	On             string            `json:"on"`
	Match          HookMatch         `json:"match"`
	When           *string           `json:"when,omitempty"`
	Vars           map[string]string `json:"vars,omitempty"`
	Steps          []any             `json:"steps"`
	Brief          *string           `json:"brief,omitempty"`
	Signing        *HookSigning      `json:"signing"`
	Failure        string            `json:"failure,omitempty"`
	TimeoutSeconds int64             `json:"timeoutSeconds,omitempty"`
}

// HookMatch limits the events that a hook fires on. An empty list does not
// limit the events.
type HookMatch struct {
	Tools        []string `json:"tools,omitempty"`
	Lines        []string `json:"lines,omitempty"`
	Stations     []string `json:"stations,omitempty"`
	Repositories []string `json:"repositories,omitempty"`
	Paths        []string `json:"paths,omitempty"`
}

// HookSigning tells how a hook signs its requests. The hook signs with an
// HMAC secret or with a short-lived OIDC token for an audience.
type HookSigning struct {
	Secret        string    `json:"secret,omitempty"`
	SecretVersion *int64    `json:"secretVersion,omitempty"`
	OIDC          *HookOIDC `json:"oidc,omitempty"`
}

// HookOIDC is the audience of the OIDC tokens of a hook.
type HookOIDC struct {
	Audience string `json:"audience"`
}

// Secret is a secret resource. The client writes its value but never reads
// it back.
type Secret struct {
	Meta
	WorkspaceID  string
	Name         string
	Bindings     []SecretBinding
	Sandbox      string
	ValueVersion *int64
	RotatedAt    string
}

// SecretBinding is a host that can receive a secret, and where Spotlight injects
// the secret in the requests to that host.
type SecretBinding struct {
	Host     string `json:"host"`
	Location string `json:"location"`
	Name     string `json:"name,omitempty"`
	Prefix   string `json:"prefix"`
}

// SecretInput is the input to write a secret. The client sends Value only
// when Spotlight must store the value or a new value.
type SecretInput struct {
	Name         string          `json:"name"`
	Bindings     []SecretBinding `json:"bindings"`
	Sandbox      string          `json:"sandbox,omitempty"`
	Value        *string         `json:"valueWo,omitempty"`
	ValueVersion *int64          `json:"valueWoVersion,omitempty"`
}

// RunnerTrust is a workload whose tokens from its platform let a host claim
// runs through the trust.
type RunnerTrust struct {
	Meta
	WorkspaceID string
	RunnerTrustInput
}

// RunnerTrustInput is the input to write a runner trust.
type RunnerTrustInput struct {
	Key      string   `json:"key"`
	Issuer   string   `json:"issuer"`
	Subject  string   `json:"subject"`
	Audience string   `json:"audience"`
	Labels   []string `json:"labels"`

	WorkingCopies *HostWorkingCopies `json:"workingCopies"`
}

// HostWorkingCopies is where the hosts of a pool or trust keep the working
// copies of runs: a store their working copy hook reaches, and the snapshot
// that a new working copy starts from.
type HostWorkingCopies struct {
	Store string  `json:"store"`
	Base  *string `json:"base"`
}

// WorkingCopyStore is the store that working copies live in. Work goes only
// to a pool or trust that keeps working copies in it.
type WorkingCopyStore struct {
	Store string `json:"store"`
}

// OidcTrust is a CI workload that exchanges its OIDC tokens for
// short-lived workspace tokens. The CI platform stores no token.
type OidcTrust struct {
	Meta
	WorkspaceID string
	CreatedBy   string
	OidcTrustInput
}

// OidcTrustInput is the input to write an OIDC trust.
type OidcTrustInput struct {
	Key             string            `json:"key"`
	Issuer          string            `json:"issuer"`
	Audience        string            `json:"audience"`
	Subject         string            `json:"subject"`
	Claims          map[string]string `json:"claims"`
	Scopes          []string          `json:"scopes"`
	LifetimeMinutes int64             `json:"lifetimeMinutes"`
}

// RunnerPool is a pool of runners that each do one run. In pull mode, hosts
// claim runs from it with its token. In push mode, Spotlight calls its
// provision URL. The mode does not change during the life of the pool.
type RunnerPool struct {
	Meta
	WorkspaceID string
	Mode        string
	RunnerPoolInput
}

// RunnerPoolInput is the input to write a runner pool. The client sends
// Token and Provision.Secret only when the pool must use new values. The API
// never returns them.
type RunnerPoolInput struct {
	Key          string         `json:"key"`
	Labels       []string       `json:"labels"`
	MaxRuns      *int64         `json:"maxRuns,omitempty"`
	Token        string         `json:"token,omitempty"`
	TokenVersion *int64         `json:"tokenVersion,omitempty"`
	Provision    *PoolProvision `json:"provision,omitempty"`

	WorkingCopies *HostWorkingCopies `json:"workingCopies"`
}

// PoolProvision is the URL that Spotlight calls to start a runner for each
// run of a push pool, the secret that signs those calls, and the egress that
// the runners send their traffic through.
type PoolProvision struct {
	URL           string  `json:"url"`
	Secret        string  `json:"secret,omitempty"`
	SecretVersion *int64  `json:"secretVersion,omitempty"`
	Egress        *string `json:"egress,omitempty"`
	EgressTraffic *string `json:"egressTraffic,omitempty"`
}

// PlatformEgress names the egress that Spotlight operates, in place of the id
// of an egress in the workspace.
const PlatformEgress = "spotlight"

// EgressTrafficAll sends all the traffic of a run through the egress, and
// EgressTrafficBound only the traffic to the hosts that its secrets are bound
// to.
const (
	EgressTrafficAll   = "all"
	EgressTrafficBound = "bound"
)

// Egress is a service that the runners of push pools send their traffic
// through. It calls Spotlight with its token.
type Egress struct {
	Meta
	WorkspaceID string
	EgressInput
}

// EgressInput is the input to write an egress. The client sends Token only
// when the egress must use a new value. The API never returns it.
type EgressInput struct {
	Key          string `json:"key"`
	URL          string `json:"url"`
	Token        string `json:"token,omitempty"`
	TokenVersion *int64 `json:"tokenVersion,omitempty"`
}

// WorkspaceRunners is the one declaration of a workspace that tells which
// runner trusts and pools can do its work.
type WorkspaceRunners struct {
	Meta
	WorkspaceID string
	WorkspaceRunnersInput
}

// WorkspaceRunnersInput is the input to write the declaration.
type WorkspaceRunnersInput struct {
	Trusts []string `json:"trusts"`
	Pools  []string `json:"pools"`

	WorkingCopies *WorkingCopyStore `json:"workingCopies"`
}

// HarnessProfile contains the settings of a team. Spotlight sends the
// settings to each harness in the terms of that harness.
type HarnessProfile struct {
	Meta
	TeamID string
	HarnessProfileInput
}

// HarnessProfileInput is the input to write a harness profile.
type HarnessProfileInput struct {
	Key         string            `json:"key"`
	Permissions Permissions       `json:"permissions"`
	MCPServers  []MCPServer       `json:"mcpServers"`
	Native      map[string]any    `json:"native"`
	Secrets     []string          `json:"secrets"`
	Env         map[string]string `json:"env"`
}

// Permissions tell what a harness can do, what it must ask a person about
// first, and what it must never do.
type Permissions struct {
	Allow []string `json:"allow"`
	Ask   []string `json:"ask"`
	Deny  []string `json:"deny"`
}

// MCPServer is a stdio MCP server that Spotlight adds to each harness.
type MCPServer struct {
	Name    string            `json:"name"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
}

// Agent is a named agent of a team.
type Agent struct {
	Meta
	TeamID string
	// ManagedBy is app, or terraform after the first write through this API.
	ManagedBy string
	AgentInput
}

// AgentInput is the input to write an agent. An agent without an avatar or
// a harness keeps the one it has, or gets one from Spotlight. An agent
// without repositories can use all the repositories of its team.
type AgentInput struct {
	Key            string         `json:"key"`
	Name           string         `json:"name"`
	Role           string         `json:"role"`
	Avatar         *AgentAvatar   `json:"avatar,omitempty"`
	Prompt         string         `json:"prompt"`
	Harness        *string        `json:"harness,omitempty"`
	Model          *string        `json:"model,omitempty"`
	Effort         *string        `json:"effort,omitempty"`
	Repositories   *[]string      `json:"repositories,omitempty"`
	Tools          []string       `json:"tools"`
	Tasks          *AgentTasks    `json:"tasks,omitempty"`
	MonthlyCeiling int64          `json:"monthlyCeiling"`
	Routines       []AgentRoutine `json:"routines"`
}

// AgentAvatar is the shape and the color of the avatar of an agent.
type AgentAvatar struct {
	Shape string `json:"shape"`
	Color string `json:"color"`
}

// AgentTasks tells on which lines an agent starts tasks by itself.
type AgentTasks struct {
	Lines   []string `json:"lines"`
	File    string   `json:"file"`
	MaxOpen int64    `json:"maxOpen"`
}

// AgentRoutine is work that an agent does on a schedule or after an event.
type AgentRoutine struct {
	Key         string            `json:"key"`
	Cron        *string           `json:"cron,omitempty"`
	Timezone    *string           `json:"timezone,omitempty"`
	On          *string           `json:"on,omitempty"`
	Match       map[string]string `json:"match,omitempty"`
	Instruction string            `json:"instruction"`
}

// Position is a pattern that identifies where an expression can be, with
// [*] for any index or key.
type Position struct {
	Position string
	Returns  string
}

// ExpressionError is something wrong with an expression.
type ExpressionError struct {
	Message    string
	Span       *Span
	Suggestion string
}

// Span is a part of an expression, in characters. The span does not contain
// End.
type Span struct {
	Start int
	End   int
}

// ExpressionWarning is something in the definition that an expression can
// fail to expect.
type ExpressionWarning struct {
	Position string
	Message  string
}

// ExpressionCheck is the result of the check of one expression.
type ExpressionCheck struct {
	Type     string
	Errors   []ExpressionError
	Warnings []ExpressionWarning
}
