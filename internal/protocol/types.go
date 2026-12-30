package protocol

import (
	"encoding/json"
	"fmt"
)

// Capability is the kind of model operation handled by a protocol adapter.
type Capability string

const (
	CapabilityText          Capability = "text"
	CapabilityImage         Capability = "image"
	CapabilityVideo         Capability = "video"
	CapabilityAudio         Capability = "audio"
	CapabilityTranscription Capability = "transcription"
)

// Surface describes where an installed protocol may be selected.
func isSupportedCapability(capability Capability) bool {
	switch capability {
	case CapabilityText, CapabilityImage, CapabilityVideo, CapabilityAudio, CapabilityTranscription:
		return true
	default:
		return false
	}
}

type Surface string

const (
	SurfaceAdminSystemChannel Surface = "admin.system-channel"
	SurfaceUserCustomChannel  Surface = "user.custom-channel"
	SurfaceCanvas             Surface = "canvas"
	SurfaceCreation           Surface = "creation"
	SurfaceAgent              Surface = "agent"
)

type Status string

const (
	StatusPending    Status = "pending"
	StatusProcessing Status = "processing"
	StatusSucceeded  Status = "succeeded"
	StatusFailed     Status = "failed"
	StatusCancelled  Status = "cancelled"
)

type MediaReference struct {
	ID       string `json:"id,omitempty"`
	URL      string `json:"url,omitempty"`
	DataURL  string `json:"dataUrl,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Role     string `json:"role,omitempty"`
	MIMEType string `json:"mimeType,omitempty"`
	Name     string `json:"name,omitempty"`
	// Label is a short text caption placed immediately before this media in a chat request
	// (e.g. "Frame 2 at 0.5s" so each sampled frame carries its own moment).
	Label     string         `json:"label,omitempty"`
	Order     int            `json:"order,omitempty"`
	Weight    float64        `json:"weight,omitempty"`
	Metadata  map[string]any `json:"metadata,omitempty"`
	Ephemeral bool           `json:"ephemeral,omitempty"`
}

// OutputOptions is the provider-neutral output contract. Legacy top-level
// fields remain on GenerationRequest while callers migrate; manifests receive
// both projections and should prefer request.output for new plugins.
type OutputOptions struct {
	Count         int            `json:"count,omitempty"`
	Duration      int            `json:"duration,omitempty"`
	AspectRatio   string         `json:"aspectRatio,omitempty"`
	Width         int            `json:"width,omitempty"`
	Height        int            `json:"height,omitempty"`
	Resolution    string         `json:"resolution,omitempty"`
	Quality       string         `json:"quality,omitempty"`
	FPS           float64        `json:"fps,omitempty"`
	GenerateAudio *bool          `json:"generateAudio,omitempty"`
	Watermark     bool           `json:"watermark,omitempty"`
	Format        string         `json:"format,omitempty"`
	Options       map[string]any `json:"options,omitempty"`
}

type Message struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

// RequestTurn is one earlier thread turn replayed ahead of the current prompt.
// An assistant turn carries the answer text; a user turn carries its prompt and
// media exactly as they were sent, so the replayed prefix matches the provider's
// earlier request byte for byte.
type RequestTurn struct {
	Role   string
	Prompt string
	Images []MediaReference
	Videos []MediaReference
	Audios []MediaReference
}

// GenerationRequest is the platform contract shared by canvas, creation and agent.
// Provider-specific fields belong in Extra and are never interpreted by the host.
type GenerationRequest struct {
	Capability    Capability       `json:"capability,omitempty"`
	Model         string           `json:"model"`
	Prompt        string           `json:"prompt,omitempty"`
	Instructions  string           `json:"instructions,omitempty"`
	Messages      []Message        `json:"messages,omitempty"`
	History       []RequestTurn    `json:"-"`
	Inputs        []MediaReference `json:"inputs,omitempty"`
	Images        []MediaReference `json:"images,omitempty"`
	Videos        []MediaReference `json:"videos,omitempty"`
	Audios        []MediaReference `json:"audios,omitempty"`
	Subtitles     []MediaReference `json:"subtitles,omitempty"`
	Duration      int              `json:"duration,omitempty"`
	AspectRatio   string           `json:"aspectRatio,omitempty"`
	Resolution    string           `json:"resolution,omitempty"`
	Quality       string           `json:"quality,omitempty"`
	GenerateAudio *bool            `json:"generateAudio,omitempty"`
	Watermark     bool             `json:"watermark,omitempty"`
	ImageCount    int              `json:"imageCount,omitempty"`
	// VideoFPS is the provider-side sampling rate for native video inputs
	// (analysis/understanding). It is distinct from Output.FPS (generated video).
	VideoFPS        float64                   `json:"videoFps,omitempty"`
	Operation       string                    `json:"operation,omitempty"`
	Output          OutputOptions             `json:"output,omitempty"`
	ProviderOptions map[string]map[string]any `json:"providerOptions,omitempty"`
	ImageParameters map[string]any            `json:"imageParameters,omitempty"`
	// InterfaceType 是宿主解析后的协议接口（如 claude-api、chat-completion），
	// 不是供应商字段。宿主用它对参考素材做协议适配（如 Anthropic 线用 image 块），
	// 插件模板不应读取它。
	InterfaceType string `json:"-"`
	// BaseURL 是宿主解析后的上游基础地址，仅供宿主判断线格式（如识别 Anthropic 兼容网关），
	// 不序列化、不进供应商 body。
	BaseURL string `json:"-"`
	// LinePath 是宿主/插件解析后的创建端点路径（如 /v1/messages），仅供宿主判断线格式。
	LinePath string `json:"-"`
	// DryRun marks a planning-only build: validation may accept references that
	// would be materialized (object storage upload) before a real send.
	DryRun bool           `json:"-"`
	Extra  map[string]any `json:"extra,omitempty"`
}

type RequestContext struct {
	BaseURL string
	Request GenerationRequest
}

type PollContext struct {
	BaseURL string
	Model   string
	Request GenerationRequest
	TaskID  string
	// ResultID 是从轮询响应中提取的上游结果标识（如文件 ID），
	// 只用于独立 result 操作，不能替代轮询用的 TaskID。
	ResultID string
	Metadata map[string]any
}

type RequestSpec struct {
	Method      string              `json:"method"`
	Path        string              `json:"path"`
	OriginPath  bool                `json:"originPath,omitempty"`
	ContentType string              `json:"contentType"`
	Headers     map[string]string   `json:"headers,omitempty"`
	Query       map[string][]string `json:"query,omitempty"`
	Body        any                 `json:"body,omitempty"`
	Files       []RequestFilePart   `json:"files,omitempty"`
	Auth        ManifestAuth        `json:"auth,omitempty"`
}

type RequestFilePart struct {
	Name      string         `json:"name"`
	Filename  string         `json:"filename,omitempty"`
	MIMEType  string         `json:"mimeType,omitempty"`
	Reference MediaReference `json:"reference"`
}

type CreateResult struct {
	TaskID   string  `json:"taskId,omitempty"`
	ResultID string  `json:"resultId,omitempty"`
	Status   Status  `json:"status"`
	Result   *Result `json:"result,omitempty"`
	Message  string  `json:"message,omitempty"`
	// Stage 是上游给出的可读排队/生成阶段（如“候车 · 前面 3 条”），只用于展示。
	Stage string `json:"stage,omitempty"`
	// QueueAhead 是排在本任务前面的条数；-1 表示上游没有给出。
	QueueAhead int `json:"queueAhead,omitempty"`
}

type PollResult struct {
	TaskID     string  `json:"taskId,omitempty"`
	ResultID   string  `json:"resultId,omitempty"`
	Status     Status  `json:"status"`
	Result     *Result `json:"result,omitempty"`
	Message    string  `json:"message,omitempty"`
	Stage      string  `json:"stage,omitempty"`
	QueueAhead int     `json:"queueAhead,omitempty"`
}

type Result struct {
	Images    []MediaReference `json:"images,omitempty"`
	Videos    []MediaReference `json:"videos,omitempty"`
	Audios    []MediaReference `json:"audios,omitempty"`
	Subtitles []MediaReference `json:"subtitles,omitempty"`
	// SubtitlesSource carries the original-language subtitle track when a
	// protocol returns both translated and source subtitles (e.g. dubbing).
	SubtitlesSource []MediaReference `json:"subtitlesSource,omitempty"`
	Text            string           `json:"text,omitempty"`
	Reasoning       string           `json:"reasoning,omitempty"`
	Usage           map[string]any   `json:"usage,omitempty"`
	// Metadata carries non-media provider response extras that don't fit a
	// media/text field (e.g. H3-Image context-ir revised_prompt aspect_ratio).
	Metadata      map[string]any       `json:"metadata,omitempty"`
	Transcription *TranscriptionResult `json:"transcription,omitempty"`
}

// TranscriptionResult 是转写协议的归一结果；时间统一为毫秒。
type TranscriptionResult struct {
	Segments []TranscriptionSegment `json:"segments"`
	Language string                 `json:"language,omitempty"`
}

type TranscriptionSegment struct {
	StartMs int64  `json:"startMs"`
	EndMs   int64  `json:"endMs"`
	Text    string `json:"text"`
}

type Parameter struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Required    bool     `json:"required,omitempty"`
	Description string   `json:"description,omitempty"`
	Values      []string `json:"values,omitempty"`
	Mapping     string   `json:"mapping,omitempty"`
	// Arg tells callers where to pass this option at the tool layer: a
	// top-level tool argument (e.g. "duration"), "provider_options.<ns>.<key>"
	// or "extra.<key>". Optional.
	Arg string `json:"arg,omitempty"`
}

type Metadata struct {
	ID                      string           `json:"id"`
	Version                 string           `json:"version"`
	Name                    string           `json:"name"`
	Vendor                  string           `json:"vendor"`
	Description             string           `json:"description,omitempty"`
	Categories              []Capability     `json:"categories"`
	Scopes                  []Surface        `json:"scopes"`
	Parameters              []Parameter      `json:"parameters,omitempty"`
	ImageParameters         []ImageParameter `json:"imageParameters,omitempty"`
	Create                  string           `json:"-"`
	Agent                   string           `json:"-"`
	Poll                    string           `json:"-"`
	Cancel                  string           `json:"-"`
	ContentType             string           `json:"-"`
	Documentation           string           `json:"documentation,omitempty"`
	LegacyAliases           []string         `json:"-"`
	Enabled                 bool             `json:"enabled"`
	Installable             bool             `json:"installable"`
	Execution               string           `json:"-"`
	RequiresPublicMediaURLs bool             `json:"-"`
	// MediaTransports holds per-kind transport defaults declared by the
	// manifest (see DefaultMediaTransport).
	MediaTransports map[string]string `json:"-"`
	// ReferenceInputs / AudioOperations are provider capability metadata
	// declared by the manifest and surfaced by protocol inspection.
	ReferenceInputs []string `json:"referenceInputs,omitempty"`
	// ReferenceLimits / SlotNaming / ReferenceRoles describe reference media
	// slots for callers and agents (limits, prompt slot labels, accepted roles).
	ReferenceLimits *ManifestReferenceLimits `json:"referenceLimits,omitempty"`
	SlotNaming      map[string]string        `json:"slotNaming,omitempty"`
	ReferenceRoles  []string                 `json:"referenceRoles,omitempty"`
	AudioOperations []string                 `json:"audioOperations,omitempty"`
	// Actions lists operation names this provider's models perform (e.g. cutout,
	// layer-decomposition, video-matte, video-enhance). ModelActions overrides Actions per model.
	// Host-side routing metadata; surfaced by models list / protocol show.
	Actions      []string            `json:"actions,omitempty"`
	ModelActions map[string][]string `json:"modelActions,omitempty"`
	// Modes declares the provider's modes: request-derived modes used for
	// pricing/estimates (e.g. t2a/ta2a/video_ref) and user-selectable modes
	// (`gen --mode <id>`, marked selectable, optionally with a preset). ResolveMode
	// evaluates their When expressions; DefaultMode names the default task mode.
	Modes       []ManifestMode `json:"-"`
	DefaultMode string         `json:"defaultMode,omitempty"`
	// Upload declares the protocol's native upload step (Files API / asset
	// library): kinds it applies to and how to call it. See transport.go.
	Upload *ManifestUpload `json:"-"`
	// DetachedPolling 表示上游可能排队数小时：提交后释放 worker，由任务调度按间隔回查原任务。
	DetachedPolling bool `json:"-"`
	// IdempotentCreate 表示 create 以宿主幂等键作为上游任务 ID，同一键重复提交不会重复扣费，可安全重试。
	IdempotentCreate  bool   `json:"-"`
	UnavailableReason string `json:"-"`
	// Kind 区分生成类与处理类 provider；处理类以输入媒体为主体，不要求 prompt。
	Kind ProviderKind `json:"kind,omitempty"`
	// TextWire / AgentWire 是 create / agent 声明路径对应的宿主已知文本线格式（见 textwire.go），
	// 只对文本 provider 计算；为空表示请求和响应完全按插件自己的映射处理。
	TextWire  string `json:"-"`
	AgentWire string `json:"-"`
	// Auth 是插件声明的鉴权方式，只包含字段名和请求头写法，不含任何密钥值。
	Auth ManifestAuth `json:"-"`
}

// ProviderKind 描述 provider 的业务形态。空值等同 generation。
type ProviderKind string

const (
	ProviderKindGeneration ProviderKind = "generation"
	ProviderKindProcessing ProviderKind = "processing"
)

// IsProcessing 判断 provider 是否为处理类（画质增强、字幕擦除、插帧等）。
func (k ProviderKind) IsProcessing() bool { return k == ProviderKindProcessing }

// Manifest is the single plugin contract. A plugin may contribute providers,
// workflows, canvas nodes and other capabilities from the same package; the
// runtime chooses an execution engine per contribution without changing the
// public manifest shape.
type Manifest struct {
	APIVersion    string                `json:"apiVersion"`
	Metadata      Metadata              `json:"-"`
	Entry         string                `json:"entry,omitempty"`
	Surfaces      []string              `json:"surfaces,omitempty"`
	Runtime       ManifestRuntime       `json:"runtime,omitempty"`
	Permissions   []string              `json:"permissions,omitempty"`
	Configuration ManifestConfiguration `json:"configuration,omitempty"`
	Contributes   ManifestContributions `json:"contributes"`
	// These fields are the normalized provider projection used by the runtime.
	// They are never serialized; provider execution is described only under
	// contributes.providers.
	Create          ManifestOperation      `json:"-"`
	Upload          *ManifestUpload        `json:"-"`
	Agent           *ManifestOperation     `json:"-"`
	Poll            *ManifestOperation     `json:"-"`
	Cancel          *ManifestOperation     `json:"-"`
	ResultOperation *ManifestOperation     `json:"-"`
	Response        ManifestResponse       `json:"-"`
	AgentResponse   *ManifestAgentResponse `json:"-"`
	Auth            ManifestAuth           `json:"-"`
	Validations     []ManifestValidation   `json:"-"`
	Modes           []ManifestMode         `json:"-"`
}

// Manifest JSON is the public plugin contract. Metadata is an internal
// execution projection and is deliberately not a second wire format.
func (m Manifest) MarshalJSON() ([]byte, error) {
	type wire struct {
		APIVersion    string                `json:"apiVersion"`
		ID            string                `json:"id"`
		Name          string                `json:"name"`
		Version       string                `json:"version"`
		Author        string                `json:"author,omitempty"`
		Description   string                `json:"description,omitempty"`
		Documentation string                `json:"documentation,omitempty"`
		Entry         string                `json:"entry,omitempty"`
		Surfaces      []string              `json:"surfaces,omitempty"`
		Enabled       bool                  `json:"enabled"`
		Installable   bool                  `json:"installable,omitempty"`
		Runtime       ManifestRuntime       `json:"runtime,omitempty"`
		Permissions   []string              `json:"permissions,omitempty"`
		Configuration ManifestConfiguration `json:"configuration,omitempty"`
		Contributes   ManifestContributions `json:"contributes"`
	}
	return json.Marshal(wire{APIVersion: m.APIVersion, ID: m.Metadata.ID, Name: m.Metadata.Name, Version: m.Metadata.Version, Author: m.Metadata.Vendor, Description: m.Metadata.Description, Documentation: m.Metadata.Documentation, Entry: m.Entry, Surfaces: m.Surfaces, Enabled: m.Metadata.Enabled, Installable: m.Metadata.Installable, Runtime: m.Runtime, Permissions: m.Permissions, Configuration: m.Configuration, Contributes: m.Contributes})
}

func (m *Manifest) UnmarshalJSON(data []byte) error {
	type wire struct {
		APIVersion    string                `json:"apiVersion"`
		ID            string                `json:"id"`
		Name          string                `json:"name"`
		Version       string                `json:"version"`
		Author        string                `json:"author"`
		Description   string                `json:"description"`
		Documentation string                `json:"documentation"`
		Entry         string                `json:"entry"`
		Surfaces      []string              `json:"surfaces"`
		Enabled       *bool                 `json:"enabled"`
		Installable   bool                  `json:"installable"`
		Runtime       ManifestRuntime       `json:"runtime"`
		Permissions   []string              `json:"permissions"`
		Configuration ManifestConfiguration `json:"configuration"`
		Contributes   ManifestContributions `json:"contributes"`
	}
	var value wire
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	enabled := true
	if value.Enabled != nil {
		enabled = *value.Enabled
	}
	m.APIVersion, m.Entry, m.Surfaces, m.Runtime, m.Permissions, m.Configuration, m.Contributes = value.APIVersion, value.Entry, value.Surfaces, value.Runtime, value.Permissions, value.Configuration, value.Contributes
	m.Metadata = Metadata{ID: value.ID, Name: value.Name, Version: value.Version, Vendor: value.Author, Description: value.Description, Documentation: value.Documentation, Enabled: enabled, Installable: value.Installable}
	return nil
}

type ManifestRuntime struct {
	Backend      string `json:"backend,omitempty"`
	BackendEntry string `json:"backendEntry,omitempty"`
	Web          string `json:"web,omitempty"`
}

type ManifestConfiguration struct {
	Fields []ManifestField `json:"fields,omitempty"`
}

type ManifestField struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Label       string   `json:"label,omitempty"`
	Required    bool     `json:"required,omitempty"`
	Secret      bool     `json:"secret,omitempty"`
	Default     any      `json:"default,omitempty"`
	Description string   `json:"description,omitempty"`
	Values      []string `json:"values,omitempty"`
}

type ManifestContributions struct {
	SMSProviders     []ManifestSMSProvider     `json:"smsProviders,omitempty"`
	Providers        []ManifestProvider        `json:"providers,omitempty"`
	PaymentProviders []ManifestPaymentProvider `json:"paymentProviders,omitempty"`
	Skills           []ManifestSkill           `json:"skills,omitempty"`
	Tools            []ManifestTool            `json:"tools,omitempty"`
	Workflows        []ManifestWorkflow        `json:"workflows,omitempty"`
	CanvasNodes      []ManifestCanvasNode      `json:"canvasNodes,omitempty"`
	Transforms       []ManifestTransform       `json:"transforms,omitempty"`
	Commands         []ManifestCommand         `json:"commands,omitempty"`
	AssetSources     []string                  `json:"assetSources,omitempty"`
	UsageObservers   []string                  `json:"usageObservers,omitempty"`
	AICapabilities   []string                  `json:"aiCapabilities,omitempty"`
	Agents           []string                  `json:"agents,omitempty"`
	ImportExport     []string                  `json:"importExport,omitempty"`
}

type ManifestSMSProvider struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// ManifestTool is a declarative tool contributed by a plugin: it wraps a
// builtin catalog tool (baseTool) with fixed arguments and a caller-argument
// mapping (dotted paths into the base tool's arguments). InputSchema is the
// tool's own JSON schema. No plugin code executes for a tool call.
type ManifestTool struct {
	Name        string            `json:"name"`
	Pack        string            `json:"pack,omitempty"`
	Title       string            `json:"title,omitempty"`
	Description string            `json:"description,omitempty"`
	Policy      string            `json:"policy,omitempty"`
	BaseTool    string            `json:"baseTool"`
	Fixed       map[string]any    `json:"fixed,omitempty"`
	Map         map[string]string `json:"map,omitempty"`
	InputSchema map[string]any    `json:"inputSchema,omitempty"`
}

// ManifestSkill is a declarative markdown skill contributed by a plugin: the
// agent-facing usage guide for a provider/model family (appliesTo scopes it to
// protocols/models/capabilities/modes). Path is relative to the plugin root
// (e.g. "skills/seed-audio.md").
type ManifestSkill struct {
	Name        string              `json:"name"`
	Description string              `json:"description,omitempty"`
	WhenToUse   string              `json:"whenToUse,omitempty"`
	Path        string              `json:"path"`
	AppliesTo   map[string][]string `json:"appliesTo,omitempty"`
	Requires    []string            `json:"requires,omitempty"`
}

type ManifestPaymentProvider struct {
	ID                  string                      `json:"id"`
	Label               string                      `json:"label"`
	Icon                string                      `json:"icon"`
	CheckoutMode        string                      `json:"checkoutMode"`
	ExpiryPolicy        ManifestPaymentExpiryPolicy `json:"expiryPolicy"`
	IdentityFields      []string                    `json:"identityFields,omitempty"`
	NotificationSuccess ManifestPaymentResponse     `json:"notificationSuccess,omitempty"`
	NotificationFailure ManifestPaymentResponse     `json:"notificationFailure,omitempty"`
	// Methods 是渠道内可选支付方式的目录（名称和图标）。MethodsField 指向保存已启用方式的配置字段，
	// 值为逗号分隔的方式 ID，可写成 id:名称 增加目录外的方式；为空时目录中的方式全部启用。
	Methods      []ManifestPaymentMethod `json:"methods,omitempty"`
	MethodsField string                  `json:"methodsField,omitempty"`
}

type ManifestPaymentMethod struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Icon  string `json:"icon,omitempty"`
}

type ManifestPaymentExpiryPolicy struct {
	DefaultMinutes int `json:"defaultMinutes"`
	MinMinutes     int `json:"minMinutes"`
	MaxMinutes     int `json:"maxMinutes"`
}

type ManifestPaymentResponse struct {
	Status      int    `json:"status,omitempty"`
	ContentType string `json:"contentType,omitempty"`
	Body        string `json:"body,omitempty"`
}

type ManifestProvider struct {
	ID                      string       `json:"id"`
	Label                   string       `json:"label"`
	Kind                    ProviderKind `json:"kind,omitempty"`
	Capabilities            []Capability `json:"capabilities"`
	Scopes                  []Surface    `json:"scopes"`
	BaseURL                 string       `json:"baseUrl,omitempty"`
	RequiresPublicMediaURLs bool         `json:"requiresPublicMediaUrls,omitempty"`
	// MediaTransports overrides the default transport per media kind (e.g.
	// {"video": "url"} when only video must be a public URL while audio and
	// images may stay inline).
	MediaTransports map[string]string `json:"mediaTransports,omitempty"`
	// ReferenceInputs lists the reference media kinds the protocol can actually
	// send (image / video / audio). Host-side capability metadata only.
	ReferenceInputs []string `json:"referenceInputs,omitempty"`
	// ReferenceLimits / SlotNaming / ReferenceRoles describe reference media
	// slots for callers and agents (limits, prompt slot labels, accepted roles).
	ReferenceLimits *ManifestReferenceLimits `json:"referenceLimits,omitempty"`
	SlotNaming      map[string]string        `json:"slotNaming,omitempty"`
	ReferenceRoles  []string                 `json:"referenceRoles,omitempty"`
	// Actions / ModelActions declare operation names for routing (`gen --action`,
	// `models list --action`). A model whose id appears in ModelActions uses that
	// list instead of Actions.
	Actions      []string            `json:"actions,omitempty"`
	ModelActions map[string][]string `json:"modelActions,omitempty"`
	// AudioOperations lists audio-specific operations the protocol supports
	// (separate / dubbing / reference_video). Host-side capability metadata only.
	AudioOperations  []string             `json:"audioOperations,omitempty"`
	DetachedPolling  bool                 `json:"detachedPolling,omitempty"`
	IdempotentCreate bool                 `json:"idempotentCreate,omitempty"`
	Auth             ManifestAuth         `json:"auth,omitempty"`
	Parameters       []Parameter          `json:"parameters,omitempty"`
	ImageParameters  []ImageParameter     `json:"imageParameters,omitempty"`
	Validations      []ManifestValidation `json:"validations,omitempty"`
	// Modes declares provider modes: request-derived modes (when/estimate) for
	// pricing and/or user-selectable task modes (selectable/preset/constraints)
	// for `gen --mode <id>`. DefaultMode names the default selectable mode.
	Modes         []ManifestMode         `json:"modes,omitempty"`
	DefaultMode   string                 `json:"defaultMode,omitempty"`
	Create        ManifestOperation      `json:"create"`
	Upload        *ManifestUpload        `json:"upload,omitempty"`
	Agent         *ManifestOperation     `json:"agent,omitempty"`
	Poll          *ManifestOperation     `json:"poll,omitempty"`
	Cancel        *ManifestOperation     `json:"cancel,omitempty"`
	Result        *ManifestOperation     `json:"result,omitempty"`
	Response      ManifestResponse       `json:"response"`
	AgentResponse *ManifestAgentResponse `json:"agentResponse,omitempty"`
}

type ManifestAuth struct {
	Type        string `json:"type"`
	Field       string `json:"field"`
	SecretField string `json:"secretField,omitempty"`
	Header      string `json:"header,omitempty"`
	Prefix      string `json:"prefix,omitempty"`
	Query       string `json:"query,omitempty"`
	Username    string `json:"username,omitempty"`
	Service     string `json:"service,omitempty"`
	Region      string `json:"region,omitempty"`
}

type ManifestValidation struct {
	Assert  any    `json:"assert"`
	Message string `json:"message"`
}

// ManifestMode declares a named mode of a provider. A mode may be:
//
//   - request-derived (When + Estimate): e.g. Seed Audio t2a / ta2a / video_ref.
//     When is a manifest expression evaluated against request.*; the first mode
//     whose When is truthy wins; a mode with no When is the default. These feed
//     pricing tier matching (pack tier match.mode) and pre-run estimates.
//   - user-selectable (Selectable, Preset, Constraints): e.g. HappyWan
//     generate / reference / edit / extend. Callers pass `gen --mode <id>`;
//     Preset fills request values the caller left unset, explicit conflicting
//     flags are rejected, and Constraints document the contract.
//
// The two aspects can be combined on one entry (a mode both inferred from the
// request and selectable/presettable). A mode is selectable when Selectable is
// true, or when Selectable is omitted and the mode declares a Preset.
type ManifestMode struct {
	ID   string `json:"id"`
	When any    `json:"when,omitempty"`
	// Label and Description are optional human/agent-facing mode names
	// (the id stays the machine key).
	Label       string `json:"label,omitempty"`
	Description string `json:"description,omitempty"`
	// Estimate declares how billable meters are predicted from request inputs
	// before execution, keyed by meter name (e.g. "audio_out_seconds":
	// "video_in_seconds" meaning output audio duration equals the input video
	// duration). Used by pre-run quotes only; billing always uses usage.
	Estimate map[string]string `json:"estimate,omitempty"`
	// Selectable marks a mode callers may pick with `gen --mode <id>`. Omitted
	// defaults to true when Preset is set, false otherwise.
	Selectable *bool `json:"selectable,omitempty"`
	// Preset holds request values filled when this mode is selected through
	// `gen --mode <id>` (see ManifestModePreset).
	Preset *ManifestModePreset `json:"preset,omitempty"`
	// Constraints lists human-readable restrictions for this mode, surfaced by
	// `models list` / `capabilities show` (e.g. "requires ratio=adaptive").
	Constraints []string `json:"constraints,omitempty"`
}

// ManifestModePreset declares request defaults applied when a mode is selected
// (`vivat gen --mode <id>`). Only fields the caller left unset are filled;
// explicitly passed values must agree with the preset or the request is
// rejected. ProviderOptions keys are flat names in the protocol's own
// namespace (the engine adds the namespace): {"reference_task_type":"edit"}
// becomes providerOptions.<protocol-id>.reference_task_type=edit.
type ManifestModePreset struct {
	Duration        *int           `json:"duration,omitempty"`
	AspectRatio     string         `json:"aspectRatio,omitempty"`
	Resolution      string         `json:"resolution,omitempty"`
	Quality         string         `json:"quality,omitempty"`
	GenerateAudio   *bool          `json:"generateAudio,omitempty"`
	Watermark       *bool          `json:"watermark,omitempty"`
	ProviderOptions map[string]any `json:"providerOptions,omitempty"`
	Extra           map[string]any `json:"extra,omitempty"`
}

// ManifestReferenceLimits declares the documented reference-media limits of a
// provider (counts, prompt characters, byte/duration caps, per-role caps).
// Fields mirror the vocabulary used by model capability contracts so callers,
// agents and UIs read one consistent shape. Discovery metadata: protocol
// validations remain the enforcement authority at request time.
type ManifestReferenceLimits struct {
	PromptMaxChars int   `json:"promptMaxChars,omitempty"`
	MaxImages      int   `json:"maxImages,omitempty"`
	MaxImageBytes  int64 `json:"maxImageBytes,omitempty"`
	MaxVideos      int   `json:"maxVideos,omitempty"`
	MaxVideoBytes  int64 `json:"maxVideoBytes,omitempty"`
	MaxAudios      int   `json:"maxAudios,omitempty"`
	MaxAudioBytes  int64 `json:"maxAudioBytes,omitempty"`
	// Per-kind input media geometry / duration bounds enforced locally before
	// sending (when the input metadata is known from the asset library or a
	// local probe), so invalid inputs fail before a paid upstream call.
	MinImageWidth                int            `json:"minImageWidth,omitempty"`
	MaxImageWidth                int            `json:"maxImageWidth,omitempty"`
	MinImageHeight               int            `json:"minImageHeight,omitempty"`
	MaxImageHeight               int            `json:"maxImageHeight,omitempty"`
	MinImageAspectRatio          float64        `json:"minImageAspectRatio,omitempty"`
	MaxImageAspectRatio          float64        `json:"maxImageAspectRatio,omitempty"`
	MinVideoWidth                int            `json:"minVideoWidth,omitempty"`
	MaxVideoWidth                int            `json:"maxVideoWidth,omitempty"`
	MinVideoHeight               int            `json:"minVideoHeight,omitempty"`
	MaxVideoHeight               int            `json:"maxVideoHeight,omitempty"`
	MinVideoShortEdge            int            `json:"minVideoShortEdge,omitempty"`
	MaxVideoShortEdge            int            `json:"maxVideoShortEdge,omitempty"`
	MinVideoAspectRatio          float64        `json:"minVideoAspectRatio,omitempty"`
	MaxVideoAspectRatio          float64        `json:"maxVideoAspectRatio,omitempty"`
	MinVideoFPS                  float64        `json:"minVideoFPS,omitempty"`
	MaxVideoFPS                  float64        `json:"maxVideoFPS,omitempty"`
	MinVideoDurationSeconds      float64        `json:"minVideoDurationSeconds,omitempty"`
	MaxVideoDurationSeconds      float64        `json:"maxVideoDurationSeconds,omitempty"`
	MaxTotalVideoDurationSeconds float64        `json:"maxTotalVideoDurationSeconds,omitempty"`
	MinAudioDurationSeconds      float64        `json:"minAudioDurationSeconds,omitempty"`
	MaxAudioDurationSeconds      float64        `json:"maxAudioDurationSeconds,omitempty"`
	MaxTotalAudioDurationSeconds float64        `json:"maxTotalAudioDurationSeconds,omitempty"`
	RequireAlpha                 bool           `json:"requireAlpha,omitempty"`
	ForbidAlpha                  bool           `json:"forbidAlpha,omitempty"`
	MinAudioSampleRate           int            `json:"minAudioSampleRate,omitempty"`
	MaxAudioSampleRate           int            `json:"maxAudioSampleRate,omitempty"`
	MinAudioChannels             int            `json:"minAudioChannels,omitempty"`
	MaxAudioChannels             int            `json:"maxAudioChannels,omitempty"`
	MaxAudioBitrateKbps          int            `json:"maxAudioBitrateKbps,omitempty"`
	AllowedAudioCodecs           []string       `json:"allowedAudioCodecs,omitempty"`
	MinVideoBitrateKbps          int            `json:"minVideoBitrateKbps,omitempty"`
	MaxVideoBitrateKbps          int            `json:"maxVideoBitrateKbps,omitempty"`
	MinVideoBitDepth             int            `json:"minVideoBitDepth,omitempty"`
	MaxVideoBitDepth             int            `json:"maxVideoBitDepth,omitempty"`
	RequireSDR                   bool           `json:"requireSDR,omitempty"`
	AllowedVideoContainers       []string       `json:"allowedVideoContainers,omitempty"`
	AllowedAudioContainers       []string       `json:"allowedAudioContainers,omitempty"`
	RoleLimits                   map[string]int `json:"roleLimits,omitempty"`
}

type ManifestWorkflow struct {
	ID         string         `json:"id"`
	Label      string         `json:"label"`
	ProviderID string         `json:"providerId"`
	Capability Capability     `json:"capability"`
	Parameters []Parameter    `json:"parameters"`
	Defaults   map[string]any `json:"defaults,omitempty"`
}

type ManifestCanvasNode struct {
	ID           string         `json:"id"`
	Label        string         `json:"label"`
	DefaultTitle string         `json:"defaultTitle"`
	DefaultSize  map[string]int `json:"defaultSize"`
	Schema       map[string]any `json:"schema"`
	Renderer     string         `json:"renderer"`
}

type ManifestTransform struct {
	ID      string `json:"id"`
	Input   string `json:"input"`
	Output  string `json:"output"`
	Runtime string `json:"runtime"`
}

type ManifestCommand struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

func (r RequestSpec) Validate() error {
	if r.Method == "" || r.Path == "" {
		return fmt.Errorf("protocol request spec is incomplete")
	}
	if len(r.Files) > 0 && r.ContentType != "multipart/form-data" {
		return fmt.Errorf("protocol file parts require multipart/form-data")
	}
	return nil
}
