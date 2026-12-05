package copilot

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// cannedTransport returns the same HTTP response for every request. It keeps
// the device-flow tests free of network access.
type cannedTransport struct {
	status int
	body   string
}

func (t cannedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	body := t.body
	return &http.Response{
		StatusCode: t.status,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{},
	}, nil
}

func cannedClient(body string) *http.Client {
	return &http.Client{Transport: cannedTransport{status: 200, body: body}}
}

func TestBeginDeviceFlowParsesChallenge(t *testing.T) {
	client := cannedClient(`{"device_code":"dc123","user_code":"ABCD-1234","verification_uri":"https://github.com/login/device","expires_in":899,"interval":5}`)
	flow, err := beginDeviceFlow(t.Context(), client)
	if err != nil {
		t.Fatalf("beginDeviceFlow failed: %v", err)
	}
	if flow.UserCode != "ABCD-1234" || flow.DeviceCode != "dc123" {
		t.Fatalf("unexpected flow: %+v", flow)
	}
}

func TestBeginDeviceFlowRejectsIncompleteChallenge(t *testing.T) {
	client := cannedClient(`{"device_code":"dc123"}`)
	if _, err := beginDeviceFlow(t.Context(), client); err == nil {
		t.Fatal("expected error for incomplete challenge")
	}
}

func TestPollDeviceFlowReturnsToken(t *testing.T) {
	client := cannedClient(`{"access_token":"gh-token","token_type":"bearer"}`)
	token, err := pollDeviceFlow(t.Context(), client, "dc123", 0)
	if err != nil {
		t.Fatalf("pollDeviceFlow failed: %v", err)
	}
	if token != "gh-token" {
		t.Fatalf("unexpected token %q", token)
	}
}

func TestPollDeviceFlowReportsDenied(t *testing.T) {
	client := cannedClient(`{"error":"access_denied","error_description":"denied"}`)
	if _, err := pollDeviceFlow(t.Context(), client, "dc123", 0); err == nil {
		t.Fatal("expected denial error")
	}
}
