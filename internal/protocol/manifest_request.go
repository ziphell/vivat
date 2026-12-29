// 声明式插件请求的求值：把清单里的表达式、查询、文件与变换（transform）
// 代入任务输入，得到最终请求。所有取值都经过白名单路径与类型规范化。

package protocol

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

func buildManifestOperation(operation ManifestOperation, auth ManifestAuth, request GenerationRequest, taskID string) (RequestSpec, error) {
	return buildManifestOperationWithEnv(operation, auth, request, taskID, nil)
}

// buildManifestOperationWithEnv 允许宿主为单次请求追加只读变量（如上传步骤的当前 media）；
// request 与 taskId 始终由宿主提供，追加变量不能覆盖它们。
func buildManifestOperationWithEnv(operation ManifestOperation, auth ManifestAuth, request GenerationRequest, taskID string, extra map[string]any) (RequestSpec, error) {
	requestValues := manifestRequestValues(request)
	env := map[string]any{"request": requestValues, "taskId": taskID}
	for key, value := range extra {
		if _, reserved := env[key]; !reserved {
			env[key] = value
		}
	}
	var body any
	if operation.Body != nil {
		value, err := evaluateManifestValue(operation.Body, env)
		if err != nil {
			return RequestSpec{}, fmt.Errorf("evaluate request body: %w", err)
		}
		body = normalizeManifestValue(value)
	} else if len(operation.Fields) > 0 {
		legacyBody := make(map[string]any, len(operation.Fields))
		for key, expression := range operation.Fields {
			value := manifestExpressionValue(expression, request, taskID)
			if value == nil {
				continue
			}
			setMapPath(legacyBody, key, value)
		}
		body = normalizeManifestValue(legacyBody)
	}
	pathValue := any(operation.Path)
	if operation.PathTemplate != nil {
		pathValue = operation.PathTemplate
	}
	evaluatedPath, err := evaluateManifestValue(pathValue, env)
	if err != nil {
		return RequestSpec{}, fmt.Errorf("evaluate request path: %w", err)
	}
	path := strings.ReplaceAll(manifestString(evaluatedPath), "{{taskId}}", url.PathEscape(taskID))
	// Model identifiers from async aggregators commonly contain path segments
	// (for example openai/gpt-image/edit). Escape each segment while preserving
	// the provider's intentional slash separators in the manifest path.
	escapedModel := strings.ReplaceAll(url.PathEscape(request.Model), "%2F", "/")
	path = strings.ReplaceAll(path, "{{model}}", escapedModel)
	path = interpolateManifestString(path, env)
	if strings.Contains(path, "//") {
		return RequestSpec{}, fmt.Errorf("evaluated request path %q contains an empty path segment — a required path parameter (for example voice_id) is empty; pass it explicitly (e.g. --extra audioVoice=<id>)", path)
	}
	if !isRelativePath(path) {
		return RequestSpec{}, fmt.Errorf("evaluated request path must be relative: %q", path)
	}
	headers, err := evaluateManifestStringMap(operation.Headers, env)
	if err != nil {
		return RequestSpec{}, fmt.Errorf("evaluate request headers: %w", err)
	}
	query, err := evaluateManifestQuery(operation.Query, env)
	if err != nil {
		return RequestSpec{}, fmt.Errorf("evaluate request query: %w", err)
	}
	files, err := evaluateManifestFiles(operation.Files, env)
	if err != nil {
		return RequestSpec{}, err
	}
	contentTypeValue := any(operation.ContentType)
	if operation.ContentTypeTemplate != nil {
		contentTypeValue = operation.ContentTypeTemplate
	}
	evaluatedContentType, err := evaluateManifestValue(contentTypeValue, env)
	if err != nil {
		return RequestSpec{}, fmt.Errorf("evaluate request content type: %w", err)
	}
	contentType := defaultValue(manifestString(evaluatedContentType), "application/json")
	return RequestSpec{Method: strings.ToUpper(operation.Method), Path: path, OriginPath: operation.OriginPath, ContentType: contentType, Headers: headers, Query: query, Body: body, Files: files, Auth: auth}, nil
}

func evaluateManifestStringMap(values map[string]any, env map[string]any) (map[string]string, error) {
	if len(values) == 0 {
		return nil, nil
	}
	result := make(map[string]string, len(values))
	for key, template := range values {
		value, err := evaluateManifestValue(template, env)
		if err != nil {
			return nil, err
		}
		if text := strings.TrimSpace(manifestString(value)); text != "" {
			result[key] = text
		}
	}
	return result, nil
}

func evaluateManifestQuery(values map[string]any, env map[string]any) (map[string][]string, error) {
	if len(values) == 0 {
		return nil, nil
	}
	result := make(map[string][]string, len(values))
	for key, template := range values {
		value, err := evaluateManifestValue(template, env)
		if err != nil {
			return nil, err
		}
		for _, item := range manifestArray(value) {
			if text := strings.TrimSpace(manifestString(item)); text != "" {
				result[key] = append(result[key], text)
			}
		}
	}
	return result, nil
}

func evaluateManifestFiles(parts []ManifestFilePart, env map[string]any) ([]RequestFilePart, error) {
	result := make([]RequestFilePart, 0)
	for _, part := range parts {
		source, err := evaluateManifestValue(part.Source, env)
		if err != nil {
			return nil, fmt.Errorf("evaluate multipart file %q: %w", part.Name, err)
		}
		filename, err := evaluateManifestValue(part.Filename, env)
		if err != nil {
			return nil, fmt.Errorf("evaluate multipart filename %q: %w", part.Name, err)
		}
		mimeType, err := evaluateManifestValue(part.MIMEType, env)
		if err != nil {
			return nil, fmt.Errorf("evaluate multipart MIME type %q: %w", part.Name, err)
		}
		for index, value := range manifestArray(source) {
			references := mediaReferencesFromManifestValue(value, "file", false)
			for _, reference := range references {
				name := strings.TrimSpace(manifestString(filename))
				if name == "" {
					name = reference.Name
				}
				if name == "" {
					name = fmt.Sprintf("%s-%d", part.Name, index+1)
				}
				contentType := strings.TrimSpace(manifestString(mimeType))
				if contentType == "" {
					contentType = reference.MIMEType
				}
				result = append(result, RequestFilePart{Name: part.Name, Filename: name, MIMEType: contentType, Reference: reference})
			}
		}
	}
	return result, nil
}

func normalizeManifestValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		if len(v) == 0 {
			return v
		}
		isSequential := true
		for i := 0; i < len(v); i++ {
			if _, ok := v[strconv.Itoa(i)]; !ok {
				isSequential = false
				break
			}
		}
		if isSequential {
			arr := make([]any, len(v))
			for i := 0; i < len(v); i++ {
				arr[i] = normalizeManifestValue(v[strconv.Itoa(i)])
			}
			return arr
		}
		res := make(map[string]any, len(v))
		for k, val := range v {
			res[k] = normalizeManifestValue(val)
		}
		return res
	case []any:
		arr := make([]any, len(v))
		for i, val := range v {
			arr[i] = normalizeManifestValue(val)
		}
		return arr
	default:
		return value
	}
}

func manifestExpressionValue(expression string, request GenerationRequest, taskID string) any {
	expression = strings.TrimSpace(expression)
	source := expression
	transforms := []string{}
	if separator := strings.IndexByte(expression, '|'); separator >= 0 {
		source = strings.TrimSpace(expression[:separator])
		transforms = strings.Split(expression[separator+1:], "|")
	}

	var value any
	switch {
	case source == "taskId":
		value = taskID
	case strings.HasPrefix(source, "request."):
		value = pathValue(manifestRequestValues(request), strings.TrimPrefix(source, "request."))
	default:
		value = source
	}
	for _, transform := range transforms {
		value = applyManifestTransform(value, transform, request)
		if value == nil {
			break
		}
	}
	return value
}

// manifestRequestValues is deliberately a small, JSON-shaped view of the
// platform request. It lets uploaded manifests address media items by index
// without exposing Go structs or adding provider-specific host code.
// manifestUserContent builds one user message's content array (text first, then each media with
// its label). History turns and the current turn both go through it, so a replayed turn keeps the
// exact block shape it had when it was current.
func manifestUserContent(prompt string, images, videos, audios []MediaReference, isClaudeWire bool) []any {
	userContent := make([]any, 0)
	if strings.TrimSpace(prompt) != "" {
		userContent = append(userContent, map[string]any{"type": "text", "text": prompt})
	}
	for _, img := range images {
		val := defaultValue(img.URL, img.DataURL)
		if val == "" {
			continue
		}
		if label := strings.TrimSpace(img.Label); label != "" {
			userContent = append(userContent, map[string]any{"type": "text", "text": label})
		}
		if isClaudeWire {
			source := map[string]any{"type": "url", "url": val}
			if strings.HasPrefix(val, "data:") {
				if mimeType, data, ok := manifestSplitDataURL(val); ok {
					source = map[string]any{"type": "base64", "media_type": mimeType, "data": data}
				}
			}
			userContent = append(userContent, map[string]any{"type": "image", "source": source})
		} else {
			userContent = append(userContent, map[string]any{"type": "image_url", "image_url": map[string]any{"url": val}})
		}
	}
	for _, vid := range videos {
		val := defaultValue(vid.URL, vid.DataURL)
		if val != "" {
			userContent = append(userContent, map[string]any{"type": "video_url", "video_url": map[string]any{"url": val}})
		}
	}
	for _, aud := range audios {
		val := defaultValue(aud.URL, aud.DataURL)
		if val != "" {
			userContent = append(userContent, map[string]any{"type": "audio_url", "audio_url": map[string]any{"url": val}})
		}
	}
	return userContent
}

func manifestRequestValues(request GenerationRequest) map[string]any {
	// Anthropic Messages 等协议拒绝 OpenAI image_url 内容块（HTTP 422 unknown variant）；
	// 参考图必须组 type=image + source(base64|url) 块。按宿主解析的协议接口判断线格式；
	// 接口 id 缺失或不可信（如渠道 api_format 标成 openai 但实际打 /messages）时，
	// 退回按端点 + BaseURL 形态识别，覆盖社区里 Anthropic 兼容网关的多种写法。
	isClaudeWire := request.InterfaceType == TextWireClaude
	if !isClaudeWire && request.Capability == CapabilityText {
		isClaudeWire = TextWireForPath(request.LinePath) == TextWireClaude ||
			AnthropicWireForBaseURL(request.BaseURL)
	}
	userContent := manifestUserContent(request.Prompt, request.Images, request.Videos, request.Audios, isClaudeWire)
	messages := make([]any, 0, len(request.History)*2+len(request.Messages)+2)
	// instructions 是统一的系统指令字段，但多数 OpenAI 系协议只映射 request.messages。
	// 系统指令必须进入消息数组，否则会被静默丢弃；带独立 system 字段的协议（Claude、
	// Gemini、Responses）在各自模板里过滤 system 角色，不会重复发送。
	if instructions := strings.TrimSpace(request.Instructions); instructions != "" && !hasSystemMessage(request.Messages) {
		messages = append(messages, map[string]any{"role": "system", "content": instructions})
	}
	// Earlier thread turns replay as real messages ahead of the current user message: the
	// prefix stays byte-identical, so the provider's prefix cache matches across follow-ups.
	for _, turn := range request.History {
		role := strings.TrimSpace(turn.Role)
		if role == "" {
			continue
		}
		if role == "user" && len(turn.Images)+len(turn.Videos)+len(turn.Audios) > 0 {
			messages = append(messages, map[string]any{
				"role":    "user",
				"content": manifestUserContent(turn.Prompt, turn.Images, turn.Videos, turn.Audios, isClaudeWire),
			})
			continue
		}
		messages = append(messages, map[string]any{"role": role, "content": turn.Prompt})
	}
	for _, message := range request.Messages {
		if strings.TrimSpace(message.Role) == "" || message.Content == nil {
			continue
		}
		messages = append(messages, map[string]any{"role": message.Role, "content": message.Content})
	}
	if len(userContent) > 0 {
		content := any(userContent)
		if len(userContent) == 1 && len(request.Images)+len(request.Videos)+len(request.Audios) == 0 {
			content = request.Prompt
		}
		messages = append(messages, map[string]any{"role": "user", "content": content})
	}

	inputs := request.Inputs
	if len(inputs) == 0 {
		inputs = append(inputs, request.Images...)
		inputs = append(inputs, request.Videos...)
		inputs = append(inputs, request.Audios...)
	}
	output := request.Output
	if output.Count == 0 {
		output.Count = request.ImageCount
	}
	if output.Duration == 0 {
		output.Duration = request.Duration
	}
	if output.AspectRatio == "" {
		output.AspectRatio = request.AspectRatio
	}
	if output.Resolution == "" {
		output.Resolution = request.Resolution
	}
	if output.Quality == "" {
		output.Quality = request.Quality
	}
	if request.GenerateAudio != nil {
		output.GenerateAudio = request.GenerateAudio
	}
	output.Watermark = output.Watermark || request.Watermark
	outputValue, _ := requestAsManifestValue(output)
	providerOptionsValue, _ := requestAsManifestValue(request.ProviderOptions)
	if providerOptionsValue == nil {
		providerOptionsValue = map[string]any{}
	}

	// Additive text projection; non-text tasks avoid decoding media twice.
	textMessages, textInput := []any{}, map[string]any{}
	if request.Capability == CapabilityText {
		textMessages, textInput = manifestTextValues(messages, request)
	}
	alias := manifestSeedAudioMP3Alias(request)
	return map[string]any{
		"textMessages":          textMessages,
		"textInput":             textInput,
		"capability":            request.Capability,
		"model":                 request.Model,
		"prompt":                request.Prompt,
		"instructions":          request.Instructions,
		"messages":              messages,
		"inputs":                manifestMediaValues(inputs, alias),
		"images":                manifestMediaValues(request.Images, alias),
		"videos":                manifestMediaValues(request.Videos, alias),
		"audios":                manifestMediaValues(request.Audios, alias),
		"subtitles":             manifestMediaValues(request.Subtitles, alias),
		"imageCount":            request.ImageCount,
		"referenceVideoSeconds": manifestReferenceVideoSeconds(request.Videos),
		"videoFps":              optionalFloatValue(request.VideoFPS),
		"duration":              request.Duration,
		"aspectRatio":           request.AspectRatio,
		"resolution":            request.Resolution,
		"quality":               request.Quality,
		"generateAudio":         optionalBoolValue(request.GenerateAudio),
		"watermark":             request.Watermark,
		"operation":             request.Operation,
		"output":                outputValue,
		"providerOptions":       providerOptionsValue,
		"extra":                 manifestRequestExtra(request),
		"dryRun":                request.DryRun,
	}
}

// manifestRequestExtra returns request.Extra with a synthesized audioSlots
// list for legacy/MaaS-style manifests that read extra.audioSlots instead of
// request.audios (e.g. maas-seed-audio-1-5). Reference audio comes first,
// then an optional voice (extra.audioVoice, speaker://<id>). An explicit
// extra.audioSlots always wins.
func optionalFloatValue(v float64) any {
	if v > 0 {
		return v
	}
	return nil
}

// optionalBoolValue converts a tri-state *bool to an untyped nil/bool for
// manifest template evaluation: nil means "unset" (so $ref yields nil and the
// body key is omitted), false/true are explicit values.
func optionalBoolValue(v *bool) any {
	if v == nil {
		return nil
	}
	return *v
}

func manifestRequestExtra(request GenerationRequest) map[string]any {
	extra := request.Extra
	if extra != nil {
		if _, exists := extra["audioSlots"]; exists {
			return extra
		}
	}
	var slots []any
	alias := manifestSeedAudioMP3Alias(request)
	for _, audio := range request.Audios {
		value := manifestDataURL(defaultValue(audio.URL, audio.DataURL), alias)
		if value == "" {
			continue
		}
		slots = append(slots, map[string]any{"kind": "audio", "uri": value})
	}
	if voice := strings.TrimSpace(manifestString(extra["audioVoice"])); voice != "" {
		uri := voice
		if !strings.HasPrefix(uri, "speaker://") {
			uri = "speaker://" + uri
		}
		slots = append(slots, map[string]any{"kind": "voice", "uri": uri})
	}
	if len(slots) == 0 {
		return extra
	}
	copied := make(map[string]any, len(extra)+1)
	for k, v := range extra {
		copied[k] = v
	}
	copied["audioSlots"] = slots
	return copied
}

func hasSystemMessage(messages []Message) bool {
	for _, message := range messages {
		if strings.EqualFold(strings.TrimSpace(message.Role), "system") {
			return true
		}
	}
	return false
}

func requestAsManifestValue(value any) (any, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var result any
	if err := json.Unmarshal(encoded, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func manifestModelID(request GenerationRequest) string {
	modelID := strings.TrimSpace(request.Model)
	if separator := strings.LastIndex(modelID, "::"); separator >= 0 {
		modelID = modelID[separator+2:]
	}
	return strings.ToLower(modelID)
}

func manifestMediaValues(values []MediaReference, mp3Alias bool) []any {
	result := make([]any, 0, len(values))
	for index, value := range values {
		order := value.Order
		if order == 0 && index > 0 {
			order = index
		}
		dataURLValue := manifestDataURL(value.DataURL, mp3Alias)
		resolved := defaultValue(value.URL, dataURLValue)
		uploadID := ""
		if value.Metadata != nil {
			uploadID = manifestString(value.Metadata[MediaUploadIDKey])
		}
		result = append(result, map[string]any{
			"uploadId": uploadID,
			"id":       value.ID,
			"url":      value.URL,
			"dataUrl":  dataURLValue,
			"value":    resolved,
			"kind":     value.Kind,
			"role":     value.Role,
			"mimeType": value.MIMEType,
			"name":     value.Name,
			"label":    value.Label,
			"order":    order,
			"weight":   value.Weight,
			"metadata": value.Metadata,
			"source": map[string]any{
				"type":     manifestMediaSourceType(value),
				"value":    resolved,
				"mimeType": value.MIMEType,
			},
			"ephemeral": value.Ephemeral,
		})
	}
	return result
}

// manifestSeedAudioMP3Alias reports whether the protocol expects MP3 data
// URIs spelled with the non-standard audio/mp3 alias. Seed Audio 1.5 on Ark
// and MaaS gateways reject data:audio/mpeg;... with HTTP 400; other
// protocols keep the IANA audio/mpeg header.
func manifestSeedAudioMP3Alias(request GenerationRequest) bool {
	id := strings.ToLower(strings.TrimSpace(request.InterfaceType))
	switch {
	case strings.Contains(id, "seed-audio"):
		return true
	case id == "volcengine-ark-audio", id == "volcengine-ark-audio-separate", id == "volcengine-ark-video-dubbing":
		return true
	}
	return false
}

// manifestDataURL rewrites MP3 data-URI headers to audio/mp3 when the
// protocol wants that alias. Media keeps the IANA type audio/mpeg internally.
// manifestReferenceVideoSeconds returns the total reference-video duration in
// seconds when every reference video carries a known positive duration; nil
// otherwise. It is an estimate/pre-authorization hint only, never settlement
// evidence (the gateway ignores it for final billing and strips it upstream).
func manifestReferenceVideoSeconds(values []MediaReference) any {
	if len(values) == 0 {
		return nil
	}
	total := 0.0
	for _, value := range values {
		if value.Metadata == nil {
			return nil
		}
		var duration float64
		switch d := value.Metadata[MediaDurationSecondsKey].(type) {
		case float64:
			duration = d
		case float32:
			duration = float64(d)
		case int:
			duration = float64(d)
		case int64:
			duration = float64(d)
		case json.Number:
			parsed, err := d.Float64()
			if err != nil {
				return nil
			}
			duration = parsed
		default:
			return nil
		}
		if duration <= 0 {
			return nil
		}
		total += duration
	}
	if total <= 0 {
		return nil
	}
	return total
}

func manifestDataURL(value string, mp3Alias bool) string {
	if !mp3Alias {
		return value
	}
	const oldPrefix = "data:audio/mpeg;"
	if len(value) >= len(oldPrefix) && strings.EqualFold(value[:len(oldPrefix)], oldPrefix) {
		return "data:audio/mp3;" + value[len(oldPrefix):]
	}
	return value
}

// MediaUploadIDKey 是宿主执行上传步骤后写入 MediaReference.Metadata 的上游素材 ID 键，
// 清单模板通过 media.uploadId 读取。
const MediaUploadIDKey = "uploadId"

func manifestMediaSourceType(value MediaReference) string {
	if value.DataURL != "" {
		return "data"
	}
	if value.URL != "" {
		return "url"
	}
	return "unknown"
}

func applyManifestTransform(value any, transform string, request GenerationRequest) any {
	transform = strings.ToLower(strings.TrimSpace(transform))
	if transform == "bool" || transform == "boolean" {
		switch v := value.(type) {
		case bool:
			return v
		case string:
			s := strings.ToLower(strings.TrimSpace(v))
			return s == "true" || s == "1" || s == "yes"
		case int, int64, float64:
			return v != 0
		default:
			return false
		}
	}
	if transform == "int" || transform == "integer" {
		switch v := value.(type) {
		case int:
			return v
		case int64:
			return int(v)
		case float64:
			return int(v)
		case string:
			if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
				return n
			}
			return 0
		default:
			return 0
		}
	}
	if transform == "omit_zero" {
		switch v := value.(type) {
		case int:
			if v == 0 {
				return nil
			}
		case int64:
			if v == 0 {
				return nil
			}
		case float64:
			if v == 0 {
				return nil
			}
		case string:
			if strings.TrimSpace(v) == "0" || strings.TrimSpace(v) == "" {
				return nil
			}
		}
	}
	cleanModel := manifestModelID(request)
	if strings.HasPrefix(transform, "omit_unless_model_contains:") {
		needle := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(transform, "omit_unless_model_contains:")))
		if needle == "" || !strings.Contains(cleanModel, needle) {
			return nil
		}
	}
	if strings.HasPrefix(transform, "omit_if_model_contains:") {
		needle := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(transform, "omit_if_model_contains:")))
		if needle != "" && strings.Contains(cleanModel, needle) {
			return nil
		}
	}
	if strings.HasPrefix(transform, "omit_unless_model_equals:") {
		target := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(transform, "omit_unless_model_equals:")))
		if target == "" || cleanModel != target {
			return nil
		}
	}
	if strings.HasPrefix(transform, "omit_if_model_equals:") {
		target := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(transform, "omit_if_model_equals:")))
		if target != "" && cleanModel == target {
			return nil
		}
	}
	text, ok := value.(string)
	if transform == "omit_empty" && (!ok || strings.TrimSpace(text) == "") {
		return nil
	}
	if transform == "omit_auto" && (!ok || strings.TrimSpace(text) == "" || strings.EqualFold(strings.TrimSpace(text), "auto") || strings.EqualFold(strings.TrimSpace(text), "default")) {
		return nil
	}
	if !ok {
		return value
	}
	switch transform {
	case "trim":
		return strings.TrimSpace(text)
	case "lower", "lowercase":
		return strings.ToLower(text)
	case "upper", "uppercase":
		return strings.ToUpper(text)
	case "resolution_p":
		if regexp.MustCompile(`^\d+$`).MatchString(strings.TrimSpace(text)) {
			return strings.TrimSpace(text) + "p"
		}
		return text
	case "video-resolution", "video_resolution", "videoresolution":
		// Compatibility for already-installed 1.0.1 manifests. New plugins
		// should declare exact enum values and use generic string transforms.
		return normalizeLegacyManifestVideoResolution(text)
	default:
		return value
	}
}

func normalizeLegacyManifestVideoResolution(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))
	if normalized == "" {
		return ""
	}
	for _, char := range normalized {
		if char < '0' || char > '9' {
			return normalized
		}
	}
	return normalized + "p"
}

func pathValue(payload map[string]any, path string) any {
	return manifestPathValue(payload, path)
}

func arrayValue(value any) []any {
	items, _ := value.([]any)
	return items
}

func firstPathValue(payload map[string]any, paths ...string) string {
	for _, path := range paths {
		value := pathValue(payload, path)
		if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
			return strings.TrimSpace(text)
		}
	}
	return ""
}

// manifestSplitDataURL 解析 data:<mime>;base64,<data> 形式的内嵌媒体，
// 返回 MIME 类型与 base64 数据。Anthropic image 块要求 source 里分开携带二者。
func manifestSplitDataURL(value string) (string, string, bool) {
	if !strings.HasPrefix(value, "data:") {
		return "", "", false
	}
	separator := strings.Index(value, ",")
	if separator <= len("data:") {
		return "", "", false
	}
	header := strings.TrimPrefix(value[:separator], "data:")
	if !strings.HasSuffix(header, ";base64") {
		return "", "", false
	}
	data := value[separator+1:]
	if data == "" {
		return "", "", false
	}
	return strings.TrimSuffix(header, ";base64"), data, true
}
