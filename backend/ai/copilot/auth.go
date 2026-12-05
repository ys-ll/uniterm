package copilot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// oauthClientID is the OAuth app identity used for the GitHub device flow.
	// GitHub does not publish first-party Copilot API credentials for third
	// parties; community clients (gptel, copilot-api, ...) reuse the VS Code
	// Copilot plugin registration, which requests only identity scopes. It
	// can be overridden for testing via COPILOT_OAUTH_CLIENT_ID.
	oauthClientID = "Iv1.b507a08c87ecfe98"

	deviceCodeURL = "https://github.com/login/device/code"
	oauthTokenURL = "https://github.com/login/oauth/access_token"
)

// LoginChallenge is safe to expose to the settings UI; it contains only the
// one-time device code and public verification URL, never a reusable token.
type LoginChallenge struct {
	FlowID          string `json:"flowId"`
	UserCode        string `json:"userCode"`
	VerificationURI string `json:"verificationUri"`
	ExpiresIn       int64  `json:"expiresIn"`
	Interval        int64  `json:"interval"`
}

// deviceCodeResponse mirrors GitHub's device authorization payload.
type deviceCodeResponse struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int64  `json:"expires_in"`
	Interval        int64  `json:"interval"`
}

// oauthTokenResponse mirrors GitHub's access token polling payload.
type oauthTokenResponse struct {
	AccessToken string `json:"access_token"`
	Error       string `json:"error"`
	ErrorDesc   string `json:"error_description"`
}

// beginDeviceFlow starts a GitHub OAuth device authorization flow. The result
// only carries a one-time user code and public URL; the device code is a
// short-lived secret and never leaves the backend.
func beginDeviceFlow(ctx context.Context, client *http.Client) (*deviceCodeResponse, error) {
	form := url.Values{
		"client_id": {oauthClientID},
		"scope":     {"read:user"},
		"audience":  {"api.githubcopilot.com"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, deviceCodeURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("build device flow request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := doRequest(ctx, client, req, "GitHub device authorization")
	if err != nil {
		return nil, err
	}
	var payload deviceCodeResponse
	if err := json.Unmarshal(resp, &payload); err != nil {
		return nil, fmt.Errorf("decode GitHub device authorization: %w", err)
	}
	if payload.DeviceCode == "" || payload.UserCode == "" || payload.VerificationURI == "" {
		return nil, errors.New("GitHub returned an incomplete device-code challenge")
	}
	if payload.Interval <= 0 {
		payload.Interval = 5
	}
	return &payload, nil
}

// pollDeviceFlow polls GitHub until the user authorizes, denies, or the flow
// expires. Slow-down responses extend the polling interval as required by the
// device flow specification.
func pollDeviceFlow(ctx context.Context, client *http.Client, deviceCode string, interval int64) (string, error) {
	if interval <= 0 {
		interval = 5
	}
	for {
		form := url.Values{
			"client_id":   {oauthClientID},
			"device_code": {deviceCode},
			"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, oauthTokenURL, strings.NewReader(form.Encode()))
		if err != nil {
			return "", fmt.Errorf("build device flow poll request: %w", err)
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, err := doRequest(ctx, client, req, "GitHub device flow polling")
		if err != nil {
			return "", err
		}
		var payload oauthTokenResponse
		if err := json.Unmarshal(resp, &payload); err != nil {
			return "", fmt.Errorf("decode GitHub device flow poll: %w", err)
		}
		switch payload.Error {
		case "":
			if payload.AccessToken == "" {
				return "", errors.New("GitHub device flow returned no access token")
			}
			return payload.AccessToken, nil
		case "authorization_pending":
			// Keep polling; fall through to the sleep below.
		case "slow_down":
			interval += 5
		case "expired_token":
			return "", errors.New("GitHub sign-in expired; please start the sign-in again")
		case "unsupported_grant_type", "incorrect_client_credentials", "incorrect_device_code", "access_denied":
			if payload.Error == "access_denied" {
				return "", errors.New("GitHub sign-in was denied")
			}
			return "", fmt.Errorf("GitHub sign-in failed: %s", payload.Error)
		default:
			return "", fmt.Errorf("GitHub sign-in failed: %s", payload.Error)
		}
		select {
		case <-ctx.Done():
			if ctx.Err() == context.Canceled {
				return "", errors.New("GitHub sign-in was cancelled")
			}
			return "", fmt.Errorf("GitHub sign-in poll: %w", ctx.Err())
		case <-time.After(time.Duration(interval) * time.Second):
		}
	}
}
