// Package host executes protocol adapters over HTTP: create → poll → result.
package host

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/trace"
	"github.com/vivat-ai/vivat/internal/uploadcache"
	"github.com/vivat-ai/vivat/internal/version"
)

// Provider is the runtime credential set for one configured provider instance.
type Provider struct {
	ID         string
	ProtocolID string
	BaseURL    string
	APIKey     string
	SecretKey  string
	Headers    map[string]string
}

// Host performs protocol HTTP exchanges.
type Host struct {
	Client *http.Client
	// Trace, when set, records redacted request/response summaries for every
	// upstream HTTP exchange (VIVAT_TRACE=1).
	Trace *trace.Logger
}

// SetTrace attaches an HTTP trace logger to the host.
func (h *Host) SetTrace(logger *trace.Logger) { h.Trace = logger }

// New returns a Host with a plain HTTP client. vivat is local-first: the user
// configures the provider endpoints, so localhost and private networks are
// allowed (unlike a multi-tenant server, where SSRF guards would apply).
func New() *Host {
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          20,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
	return &Host{Client: &http.Client{Transport: transport}}
}

// Options controls the polling loop.
type Options struct {
	PollInterval time.Duration
	PollMax      time.Duration
	Timeout      time.Duration
	Progress     func(stage string)
	// OnTaskID is called once the upstream task id is known (and again when a
	// poll discovers a ResultID), so the caller can persist it for resume.
	OnTaskID func(taskID, resultID string)
}

// Outcome is the final normalized result of a generation request.
type Outcome struct {
	TaskID string
	Status protocol.Status
	Result *protocol.Result
	Usage  map[string]any
}

// HTTPError reports a non-2xx upstream response.
type HTTPError struct {
	StatusCode int
	Message    string
}

func (e *HTTPError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("upstream HTTP %d", e.StatusCode)
	}
	return fmt.Sprintf("upstream HTTP %d: %s", e.StatusCode, e.Message)
}

const maxResponseBytes = 512 << 20

func (h *Host) do(ctx context.Context, p Provider, spec protocol.RequestSpec) ([]byte, http.Header, string, error) {
	if err := spec.Validate(); err != nil {
		return nil, nil, "", err
	}
	method := strings.ToUpper(strings.TrimSpace(spec.Method))
	body, contentType, err := buildBody(ctx, h, p, spec)
	if err != nil {
		return nil, nil, "", err
	}
	requestURLValue, err := requestURL(p.BaseURL, spec)
	if err != nil {
		return nil, nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, method, requestURLValue, body)
	if err != nil {
		return nil, nil, "", err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for name, value := range spec.Headers {
		req.Header.Set(name, value)
	}
	for name, value := range p.Headers {
		req.Header.Set(name, value)
	}
	if err := applyAuth(req, p, spec.Auth); err != nil {
		return nil, nil, "", err
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "vivat/"+version.Version)
	}

	var traceRecord map[string]any
	traceStart := time.Now()
	if h.Trace != nil {
		traceRecord = map[string]any{
			"method":         method,
			"url":            trace.MaskURL(requestURLValue),
			"requestHeaders": trace.RedactHeaders(req.Header),
		}
		if len(spec.Files) > 0 {
			files := make([]any, 0, len(spec.Files))
			for _, file := range spec.Files {
				files = append(files, map[string]any{
					"field":     file.Name,
					"filename":  file.Filename,
					"mimeType":  file.MIMEType,
					"reference": trace.SummarizeValue(map[string]any{"url": file.Reference.URL, "dataUrl": file.Reference.DataURL, "mimeType": file.Reference.MIMEType, "name": file.Reference.Name}, 0),
				})
			}
			traceRecord["requestFiles"] = files
		}
		if spec.Body != nil {
			traceRecord["requestBody"] = trace.SummarizeValue(spec.Body, 0)
		}
	}
	emitTrace := func(status int, header http.Header, respType string, body []byte, err error) {
		if traceRecord == nil || h.Trace == nil {
			return
		}
		if status > 0 {
			traceRecord["status"] = status
		}
		if header != nil {
			traceRecord["responseHeaders"] = trace.RedactHeaders(header)
		}
		if respType != "" {
			traceRecord["responseContentType"] = respType
		}
		if body != nil {
			traceRecord["responseBody"] = trace.SummarizeBody(body, respType)
		}
		if err != nil {
			traceRecord["error"] = err.Error()
		}
		traceRecord["durationMs"] = time.Since(traceStart).Milliseconds()
		h.Trace.Event("http", traceRecord)
	}
	resp, err := h.Client.Do(req)
	if err != nil {
		wrapped := fmt.Errorf("upstream request failed: %w", err)
		emitTrace(0, nil, "", nil, wrapped)
		return nil, nil, "", wrapped
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		wrapped := fmt.Errorf("read upstream response: %w", err)
		emitTrace(resp.StatusCode, resp.Header, resp.Header.Get("Content-Type"), nil, wrapped)
		return nil, nil, "", wrapped
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		httpErr := &HTTPError{StatusCode: resp.StatusCode, Message: extractErrorMessage(data)}
		emitTrace(resp.StatusCode, resp.Header, resp.Header.Get("Content-Type"), data, nil)
		return nil, resp.Header, resp.Header.Get("Content-Type"), httpErr
	}
	emitTrace(resp.StatusCode, resp.Header, resp.Header.Get("Content-Type"), data, nil)
	return data, resp.Header, resp.Header.Get("Content-Type"), nil
}

// DoSpec executes one protocol request spec and returns the raw response body.
// It is the single-shot path for callers that build their own spec, such as the
// tool-capable agent text call (protocol.AgentAdapter.BuildAgent).
func (h *Host) DoSpec(ctx context.Context, p Provider, spec protocol.RequestSpec) ([]byte, error) {
	data, _, _, err := h.do(ctx, p, spec)
	return data, err
}

func extractErrorMessage(body []byte) string {
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err == nil {
		for _, path := range [][]string{
			{"error", "message"}, {"message"}, {"msg"}, {"detail"},
			{"base_resp", "status_msg"}, {"error"},
		} {
			if value := lookupPath(payload, path); value != "" {
				return truncate(value, 400)
			}
		}
	}
	text := strings.TrimSpace(string(body))
	return truncate(text, 400)
}

func lookupPath(payload map[string]any, path []string) string {
	var cur any = payload
	for _, key := range path {
		obj, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur = obj[key]
	}
	switch v := cur.(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return fmt.Sprintf("%v", v)
	default:
		return ""
	}
}

func truncate(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	return s[:limit] + "…"
}

// Execute runs one generation request against the adapter: upload reference
// media when the manifest declares an upload step, create, then poll until a
// terminal state (or fetch the result via the result endpoint when needed).
func (h *Host) Execute(ctx context.Context, p Provider, adapter protocol.Adapter, request protocol.GenerationRequest, opts Options) (*Outcome, error) {
	if opts.PollInterval <= 0 {
		opts.PollInterval = time.Second
	}
	if opts.PollMax <= 0 {
		opts.PollMax = 5 * time.Second
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 30 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()

	request.BaseURL = p.BaseURL
	if request.InterfaceType == "" {
		request.InterfaceType = p.ProtocolID
	}
	if len(request.Inputs) == 0 {
		request.Inputs = append(request.Inputs, request.Images...)
		request.Inputs = append(request.Inputs, request.Videos...)
		request.Inputs = append(request.Inputs, request.Audios...)
	}
	if err := h.uploadMedia(ctx, p, adapter, &request); err != nil {
		return nil, err
	}

	spec, err := adapter.BuildCreate(ctx, protocol.RequestContext{BaseURL: p.BaseURL, Request: request})
	if err != nil {
		return nil, err
	}
	body, err := h.createRequest(ctx, p, adapter, request, spec, opts)
	if err != nil {
		return nil, err
	}
	var created protocol.CreateResult
	if parser, ok := adapter.(protocol.RequestAwareCreateParser); ok {
		created, err = parser.ParseCreateWithRequest(ctx, request, body)
	} else {
		created, err = adapter.ParseCreate(ctx, body)
	}
	if err != nil {
		return nil, err
	}
	switch created.Status {
	case protocol.StatusFailed, protocol.StatusCancelled:
		return nil, fmt.Errorf("%s", firstNonEmpty(created.Message, "upstream reported failure"))
	case protocol.StatusSucceeded:
		_, hasResultEndpoint := resultEndpoint(adapter)
		if resultReady(request.Capability, created.Result) || hasResultEndpoint {
			result := created.Result
			if !resultReady(request.Capability, result) {
				if result, err = h.fetchResult(ctx, p, adapter, protocol.PollContext{BaseURL: p.BaseURL, Model: request.Model, Request: request, TaskID: created.TaskID, ResultID: created.ResultID}, request, created.Result); err != nil {
					return nil, err
				}
			}
			outcome := &Outcome{TaskID: created.TaskID, Status: created.Status, Result: result}
			if result != nil {
				outcome.Usage = result.Usage
			}
			return outcome, nil
		}
	}
	taskID := created.TaskID
	if taskID == "" {
		return nil, errors.New("protocol did not return a task id")
	}
	if opts.OnTaskID != nil {
		opts.OnTaskID(taskID, created.ResultID)
	}
	if opts.Progress != nil {
		opts.Progress("submitted")
	}
	return h.pollCreated(ctx, p, adapter, request, taskID, created.ResultID, opts)
}

const idempotentCreateAttempts = 3

// idempotentCreateRetryDelay returns the wait before retrying an idempotent
// create. A variable so tests can shorten the backoff.
var idempotentCreateRetryDelay = func(attempt int, header http.Header) time.Duration {
	if d := retryAfterDuration(header); d > 0 {
		return d
	}
	return time.Duration(attempt) * 10 * time.Second
}

func hostIdempotencyKey(request protocol.GenerationRequest) string {
	if request.Extra == nil {
		return ""
	}
	if s, ok := request.Extra["idempotencyKey"].(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

// createRequest sends the create spec. Only protocols that declare
// idempotentCreate (upstream dedupes on the host idempotency key) and carry a
// non-empty key are retried: 429 / 5xx and transport errors retry up to
// idempotentCreateAttempts; other 4xx responses are not retried.
func (h *Host) createRequest(ctx context.Context, p Provider, adapter protocol.Adapter, request protocol.GenerationRequest, spec protocol.RequestSpec, opts Options) ([]byte, error) {
	attempts := 1
	if adapter.Metadata().IdempotentCreate && hostIdempotencyKey(request) != "" {
		attempts = idempotentCreateAttempts
	}
	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		body, header, _, err := h.do(ctx, p, spec)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if attempt == attempts || !retryableIdempotentCreate(err) || ctx.Err() != nil {
			return nil, err
		}
		if opts.Progress != nil {
			opts.Progress(fmt.Sprintf("retrying create (%d/%d)", attempt+1, attempts))
		}
		wait := idempotentCreateRetryDelay(attempt, header)
		if deadline, ok := ctx.Deadline(); ok {
			if remaining := time.Until(deadline); remaining < wait {
				wait = remaining
			}
		}
		if wait <= 0 {
			wait = time.Millisecond
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, errors.Join(lastErr, ctx.Err())
		case <-timer.C:
		}
	}
	return nil, lastErr
}

func retryableIdempotentCreate(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		return httpErr.StatusCode == http.StatusTooManyRequests || httpErr.StatusCode >= 500
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	return errors.Is(err, io.ErrUnexpectedEOF)
}

func retryAfterDuration(header http.Header) time.Duration {
	if header == nil {
		return 0
	}
	value := strings.TrimSpace(header.Get("Retry-After"))
	if value == "" {
		return 0
	}
	if secs, err := strconv.Atoi(value); err == nil {
		if secs <= 0 {
			return 0
		}
		if secs > 300 {
			secs = 300
		}
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(value); err == nil {
		if d := time.Until(t); d > 0 {
			if d > 5*time.Minute {
				d = 5 * time.Minute
			}
			return d
		}
	}
	return 0
}

const maxConsecutivePollErrors = 6

// isTransientPollError reports whether a poll failure is worth retrying: rate
// limits, server-side errors and transport failures are transient; other 4xx
// responses are permanent (bad auth, unknown task, invalid request).
func isTransientPollError(err error) bool {
	if err == nil {
		return false
	}
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		switch {
		case httpErr.StatusCode == http.StatusRequestTimeout,
			httpErr.StatusCode == http.StatusTooEarly,
			httpErr.StatusCode == http.StatusTooManyRequests,
			httpErr.StatusCode >= 500:
			return true
		default:
			return false
		}
	}
	return true
}

func nextPollDelay(current, max time.Duration) time.Duration {
	if current <= 0 {
		current = time.Second
	}
	next := time.Duration(float64(current) * 1.5)
	if max > 0 && next > max {
		next = max
	}
	return next
}

// pollCreated is the shared poll loop of Execute and Resume.
func (h *Host) pollCreated(ctx context.Context, p Provider, adapter protocol.Adapter, request protocol.GenerationRequest, taskID, resultID string, opts Options) (*Outcome, error) {
	delay := opts.PollInterval
	if delay <= 0 {
		delay = time.Second
	}
	if opts.PollMax <= 0 {
		opts.PollMax = 5 * time.Second
	}
	consecutiveErrors := 0
	for {
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("timed out waiting for task %s: %w", taskID, ctx.Err())
		case <-time.After(delay):
		}
		pollCtx := protocol.PollContext{BaseURL: p.BaseURL, Model: request.Model, Request: request, TaskID: taskID, ResultID: resultID}
		pollSpec, err := adapter.BuildPoll(ctx, pollCtx)
		if err != nil {
			return nil, err
		}
		payload, _, _, err := h.do(ctx, p, pollSpec)
		if err != nil {
			if ctx.Err() != nil {
				return nil, fmt.Errorf("timed out waiting for task %s: %w", taskID, ctx.Err())
			}
			if !isTransientPollError(err) {
				return nil, err
			}
			consecutiveErrors++
			if consecutiveErrors > maxConsecutivePollErrors {
				return nil, fmt.Errorf("poll task %s failed after %d transient errors: %w", taskID, consecutiveErrors, err)
			}
			if opts.Progress != nil {
				opts.Progress("poll retry: " + err.Error())
			}
			delay = nextPollDelay(delay, opts.PollMax)
			continue
		}
		consecutiveErrors = 0
		state, err := adapter.ParsePoll(ctx, pollCtx, payload)
		if err != nil {
			return nil, err
		}
		if state.ResultID != "" && state.ResultID != resultID {
			resultID = state.ResultID
			pollCtx.ResultID = resultID
			if opts.OnTaskID != nil {
				opts.OnTaskID(taskID, resultID)
			}
		}
		switch state.Status {
		case protocol.StatusFailed, protocol.StatusCancelled:
			return nil, fmt.Errorf("%s", firstNonEmpty(state.Message, "upstream reported failure"))
		case protocol.StatusSucceeded:
			pollCtx.ResultID = firstNonEmpty(state.ResultID, pollCtx.ResultID)
			result := state.Result
			if !resultReady(request.Capability, result) {
				result, err = h.fetchResult(ctx, p, adapter, pollCtx, request, state.Result)
				if err != nil {
					return nil, err
				}
			}
			outcome := &Outcome{TaskID: taskID, Status: state.Status, Result: result}
			if result != nil {
				outcome.Usage = result.Usage
			}
			return outcome, nil
		}
		if opts.Progress != nil {
			opts.Progress(firstNonEmpty(state.Stage, "processing"))
		}
		delay = nextPollDelay(delay, opts.PollMax)
	}
}

// Resume continues polling an upstream task that was created earlier (for
// example before a restart). It never uploads media or creates a new task.
func (h *Host) Resume(ctx context.Context, p Provider, adapter protocol.Adapter, request protocol.GenerationRequest, taskID, resultID string, opts Options) (*Outcome, error) {
	if strings.TrimSpace(taskID) == "" {
		return nil, errors.New("resume needs an upstream task id")
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 30 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	request.BaseURL = p.BaseURL
	if request.InterfaceType == "" {
		request.InterfaceType = p.ProtocolID
	}
	if len(request.Inputs) == 0 {
		request.Inputs = append(request.Inputs, request.Images...)
		request.Inputs = append(request.Inputs, request.Videos...)
		request.Inputs = append(request.Inputs, request.Audios...)
	}
	return h.pollCreated(ctx, p, adapter, request, taskID, resultID, opts)
}

// Cancel asks the provider to cancel an upstream task. found is false when the
// protocol has no cancel operation.
func (h *Host) Cancel(ctx context.Context, p Provider, adapter protocol.Adapter, request protocol.GenerationRequest, taskID, resultID string) (bool, error) {
	if strings.TrimSpace(taskID) == "" {
		return false, nil
	}
	request.BaseURL = p.BaseURL
	if request.InterfaceType == "" {
		request.InterfaceType = p.ProtocolID
	}
	pollCtx := protocol.PollContext{BaseURL: p.BaseURL, Model: request.Model, Request: request, TaskID: taskID, ResultID: resultID}
	spec, err := adapter.BuildCancel(ctx, pollCtx)
	if err != nil {
		return false, err
	}
	if strings.TrimSpace(spec.Method) == "" {
		return false, nil
	}
	if _, _, _, err := h.do(ctx, p, spec); err != nil {
		return true, err
	}
	return true, nil
}

func resultEndpoint(adapter protocol.Adapter) (protocol.ResultAdapter, bool) {
	resultAdapter, ok := adapter.(protocol.ResultAdapter)
	capability, hasCapability := adapter.(protocol.ResultCapability)
	return resultAdapter, ok && hasCapability && capability.ResultAvailable()
}

func resultReady(capability protocol.Capability, result *protocol.Result) bool {
	if result == nil {
		return false
	}
	switch capability {
	case protocol.CapabilityImage:
		return len(result.Images) > 0
	case protocol.CapabilityVideo:
		return len(result.Videos) > 0
	case protocol.CapabilityAudio:
		return len(result.Audios) > 0
	case protocol.CapabilityText:
		return strings.TrimSpace(result.Text) != ""
	default:
		return true
	}
}

func (h *Host) fetchResult(ctx context.Context, p Provider, adapter protocol.Adapter, pollCtx protocol.PollContext, request protocol.GenerationRequest, base *protocol.Result) (*protocol.Result, error) {
	resultAdapter, ok := resultEndpoint(adapter)
	if !ok {
		return nil, fmt.Errorf("protocol %s finished without output", adapter.Metadata().ID)
	}
	pollCtx.ResultID = firstNonEmpty(pollCtx.ResultID, "")
	spec, err := resultAdapter.BuildResult(ctx, pollCtx)
	if err != nil {
		return nil, err
	}
	data, _, contentType, err := h.do(ctx, p, spec)
	if err != nil {
		return nil, err
	}
	mimeType := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	if mimeType == "application/json" || strings.HasSuffix(mimeType, "+json") {
		state, err := adapter.ParsePoll(ctx, pollCtx, data)
		if err != nil {
			return nil, fmt.Errorf("parse result manifest: %w", err)
		}
		if state.Status == protocol.StatusFailed || state.Status == protocol.StatusCancelled {
			return nil, fmt.Errorf("%s", firstNonEmpty(state.Message, "result endpoint reported failure"))
		}
		if state.Result == nil {
			return nil, errors.New("result endpoint returned no media")
		}
		return state.Result, nil
	}
	if len(data) == 0 {
		return nil, errors.New("result endpoint returned an empty body")
	}
	if mimeType == "" || mimeType == "application/octet-stream" {
		mimeType = http.DetectContentType(data)
	}
	ref := protocol.MediaReference{DataURL: dataURL(mimeType, data), MIMEType: mimeType}
	out := &protocol.Result{}
	if base != nil {
		out.Usage = base.Usage
	}
	switch request.Capability {
	case protocol.CapabilityImage:
		out.Images = []protocol.MediaReference{ref}
	case protocol.CapabilityVideo:
		out.Videos = []protocol.MediaReference{ref}
	case protocol.CapabilityAudio:
		out.Audios = []protocol.MediaReference{ref}
	default:
		return nil, fmt.Errorf("binary result is not supported for capability %s", request.Capability)
	}
	return out, nil
}

// uploadMedia runs the manifest-declared upload step and records the returned
// upstream media ids as MediaReference.Metadata["uploadId"].
//
// Provider-side media ids are cached per tenant scope (protocol + endpoint +
// credential fingerprint, see internal/uploadcache): the same local asset is
// uploaded once per account and reused for later generations until its
// declared TTL (ManifestUpload.TTL) runs out. Rotating the credential changes
// the scope, so a stale id from another account is never reused; the cache is
// only an optimization — any failure to open or write it just uploads.
func (h *Host) uploadMedia(ctx context.Context, p Provider, adapter protocol.Adapter, request *protocol.GenerationRequest) error {
	uploader, ok := adapter.(protocol.MediaUploadAdapter)
	if !ok || len(uploader.UploadKinds()) == 0 {
		return nil
	}
	allowed := map[string]bool{}
	for _, kind := range uploader.UploadKinds() {
		allowed[kind] = true
	}
	meta := adapter.Metadata()
	ttl := meta.UploadTTL()
	flow := meta.UploadFlow()
	cache, cacheErr := uploadcache.Open(config.Home(), meta.ID, p.BaseURL, p.APIKey, p.SecretKey)
	if cacheErr != nil {
		cache = nil
	}
	uploaded := map[string]string{}
	assign := func(items []protocol.MediaReference) error {
		for i := range items {
			item := &items[i]
			// gen.Run annotates every reference with the transport resolved for
			// its kind. Only references whose transport is "upload" go through
			// the native upload step; "inline" and "url" references skip it
			// (e.g. a gateway lacking the upstream Files API is pinned to url).
			if t, _ := item.Metadata[protocol.MediaTransportKey].(string); t != "" && t != protocol.MediaTransportUpload {
				continue
			}
			value := firstNonEmpty(item.URL, item.DataURL)
			if !allowed[item.Kind] || value == "" {
				continue
			}
			key := item.Kind + "\x00" + value
			sha := contentSHA(item)
			now := time.Now()
			id := ""
			if cached, done := uploaded[key]; done {
				id = cached
			} else if cache != nil && sha != "" {
				if entry, hit := cache.Get(sha, now); hit {
					id = entry.RemoteID
					uploaded[key] = id
				}
			}
			if id == "" {
				switch flow {
				case "":
					spec, err := uploader.BuildUpload(ctx, protocol.RequestContext{BaseURL: p.BaseURL, Request: *request}, *item)
					if err != nil {
						return err
					}
					body, _, _, err := h.do(ctx, p, spec)
					if err != nil {
						return fmt.Errorf("upload reference media: %w", err)
					}
					if id, err = uploader.ParseUpload(ctx, body); err != nil {
						return err
					}
				case "gemini-files":
					uploadedID, err := h.geminiFilesUpload(ctx, p, *request, *item)
					if err != nil {
						return fmt.Errorf("upload reference media: %w", err)
					}
					id = uploadedID
				case "mediakit-upload":
					uploadedID, err := h.mediakitUpload(ctx, p, *item)
					if err != nil {
						return fmt.Errorf("upload reference media: %w", err)
					}
					id = uploadedID
				default:
					return fmt.Errorf("protocol %s: unknown upload flow %q", meta.ID, flow)
				}
				uploaded[key] = id
				if cache != nil && sha != "" {
					_ = cache.Put(sha, id, ttl, now)
				}
			}
			metadata := make(map[string]any, len(item.Metadata)+1)
			for k, v := range item.Metadata {
				metadata[k] = v
			}
			metadata[protocol.MediaUploadIDKey] = id
			item.Metadata = metadata
		}
		return nil
	}
	for _, items := range [][]protocol.MediaReference{request.Images, request.Videos, request.Audios, request.Subtitles, request.Inputs} {
		if err := assign(items); err != nil {
			return err
		}
	}
	return nil
}

// contentSHA returns the sha256 of a reference's bytes when known: carried in
// Metadata by gen.Run for assets and local files, else decoded from a data URL.
func contentSHA(item *protocol.MediaReference) string {
	if item.Metadata != nil {
		if sha, _ := item.Metadata[protocol.MediaContentSHA256Key].(string); strings.TrimSpace(sha) != "" {
			return strings.ToLower(strings.TrimSpace(sha))
		}
	}
	if d := strings.TrimSpace(item.DataURL); d != "" {
		if _, data, err := decodeDataURL(d); err == nil {
			sum := sha256.Sum256(data)
			return hex.EncodeToString(sum[:])
		}
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// ReferenceBytes resolves a media reference to raw bytes (data URL, URL or path).
func (h *Host) ReferenceBytes(ctx context.Context, ref protocol.MediaReference) ([]byte, string, error) {
	return mediaBytes(ctx, h, ref)
}

// MaskURL removes the query string (which carries signatures) from a URL.
func MaskURL(raw string) string { return maskURL(raw) }
