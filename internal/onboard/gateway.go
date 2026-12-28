package onboard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Account is the gateway user profile returned with an approved device login.
type Account struct {
	ID             string `json:"id"`
	Email          string `json:"email"`
	Role           string `json:"role,omitempty"`
	CreditsMicros  int64  `json:"creditsMicros"`
	ReservedMicros int64  `json:"reservedMicros"`
}

// ErrDeviceFlowUnsupported is returned when the gateway has no /api/device/*
// endpoints (older gateway or a non-vivat OpenAI-compatible endpoint).
var ErrDeviceFlowUnsupported = errors.New("gateway does not support device authorization")

// DeviceCode is a pending device authorization started by the CLI.
type DeviceCode struct {
	DeviceCode      string `json:"deviceCode"`
	UserCode        string `json:"userCode"`
	VerificationURI string `json:"verificationUri"`
	Interval        int    `json:"interval"`
	ExpiresIn       int    `json:"expiresIn"`
}

// DeviceToken is one poll result of POST /api/device/token.
type DeviceToken struct {
	Status  string   `json:"status"` // pending | approved | denied | expired | used
	Secret  string   `json:"secret,omitempty"`
	Prefix  string   `json:"prefix,omitempty"`
	Account *Account `json:"account,omitempty"`
}

// GatewayDeviceCode asks the gateway for a device authorization: the CLI
// shows verificationUri to the user, who logs in (or registers) in the browser
// and approves it — the account password never passes through the CLI.
func GatewayDeviceCode(ctx context.Context, client *http.Client, baseURL, clientName string) (*DeviceCode, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return nil, errors.New("缺少网关地址")
	}
	name := strings.TrimSpace(clientName)
	if name == "" {
		name = "vivat-cli"
	}
	status, body, err := gatewayPost(ctx, client, base+"/api/device/code", map[string]any{"clientName": name})
	if err != nil {
		return nil, fmt.Errorf("发起浏览器授权失败：%w", err)
	}
	if status == http.StatusNotFound || status == http.StatusMethodNotAllowed {
		return nil, ErrDeviceFlowUnsupported
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("发起浏览器授权失败（HTTP %d）：%s", status, apiErrorMessage(body, ""))
	}
	var code DeviceCode
	if err := json.Unmarshal(body, &code); err != nil {
		return nil, fmt.Errorf("解析设备授权响应失败：%w", err)
	}
	if strings.TrimSpace(code.DeviceCode) == "" || strings.TrimSpace(code.VerificationURI) == "" {
		return nil, errors.New("网关返回的设备授权信息不完整")
	}
	return &code, nil
}

// GatewayDeviceToken polls the device authorization until it is approved,
// denied or expired.
func GatewayDeviceToken(ctx context.Context, client *http.Client, baseURL, deviceCode string) (*DeviceToken, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return nil, errors.New("缺少网关地址")
	}
	status, body, err := gatewayPost(ctx, client, base+"/api/device/token", map[string]any{"deviceCode": deviceCode})
	if err != nil {
		return nil, fmt.Errorf("查询授权状态失败：%w", err)
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("查询授权状态失败（HTTP %d）：%s", status, apiErrorMessage(body, ""))
	}
	var token DeviceToken
	if err := json.Unmarshal(body, &token); err != nil {
		return nil, fmt.Errorf("解析授权状态响应失败：%w", err)
	}
	return &token, nil
}

func gatewayPost(ctx context.Context, client *http.Client, url string, payload any) (int, []byte, error) {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", UserAgent())
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return resp.StatusCode, body, nil
}
