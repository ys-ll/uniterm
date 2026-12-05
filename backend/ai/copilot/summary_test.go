package copilot

import (
	"strings"
	"testing"
)

func TestExtractTextResponseReturnsAssistantText(t *testing.T) {
	got, err := ExtractTextResponse(`{"role":"assistant","content":[{"type":"text","text":"Older exchanges are summarized."}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if got != "Older exchanges are summarized." {
		t.Fatalf("ExtractTextResponse() = %q", got)
	}
}

func TestExtractTextResponseRejectsToolCalls(t *testing.T) {
	_, err := ExtractTextResponse(`{"role":"assistant","content":[{"type":"tool_use","id":"call-1","name":"run","input":{}}]}`)
	if err == nil || !strings.Contains(err.Error(), "tool call") {
		t.Fatalf("ExtractTextResponse() error = %v, want tool-call rejection", err)
	}
}

func TestExtractTextResponseRejectsEmptyContent(t *testing.T) {
	_, err := ExtractTextResponse(`{"role":"assistant","content":[]}`)
	if err == nil {
		t.Fatal("ExtractTextResponse() error = nil, want empty response error")
	}
}
