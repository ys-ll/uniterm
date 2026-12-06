package copilot

import (
	"errors"
	"io"
	"strings"
	"testing"
)

func TestConsumeStreamTextDeltas(t *testing.T) {
	sse := strings.Join([]string{
		`data: {"id":"resp1","choices":[{"index":0,"delta":{"content":"He"}}]}`,
		`data: {"id":"resp1","choices":[{"index":0,"delta":{"content":"llo"}}]}`,
		`data: [DONE]`,
		``,
	}, "\n")
	text, calls, id, err := consumeStream(strings.NewReader(sse), nil)
	if err != nil {
		t.Fatalf("consumeStream failed: %v", err)
	}
	if text != "Hello" || id != "resp1" {
		t.Fatalf("unexpected result text=%q id=%q", text, id)
	}
	if len(calls) != 0 {
		t.Fatalf("unexpected tool calls: %+v", calls)
	}
}

func TestConsumeStreamAssemblesToolCalls(t *testing.T) {
	sse := strings.Join([]string{
		`data: {"id":"r1","choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","function":{"name":"run"}}]}}]}`,
		`data: {"id":"r1","choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"cm"}}]}}]}`,
		`data: {"id":"r1","choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"d\":\"ls\"}"}}]}}]}`,
		`data: [DONE]`,
		``,
	}, "\n")
	text, calls, _, err := consumeStream(strings.NewReader(sse), nil)
	if err != nil {
		t.Fatalf("consumeStream failed: %v", err)
	}
	if text != "" {
		t.Fatalf("unexpected text %q", text)
	}
	if len(calls) != 1 || calls[0].ID != "c1" || calls[0].Name != "run" {
		t.Fatalf("unexpected calls: %+v", calls)
	}
	if calls[0].Input["cmd"] != "ls" {
		t.Fatalf("arguments not assembled: %+v", calls[0].Input)
	}
}

func TestConsumeStreamSurfacesErrorChunk(t *testing.T) {
	sse := `data: {"error":{"message":"quota exceeded"}}`
	if _, _, _, err := consumeStream(strings.NewReader(sse), nil); err == nil {
		t.Fatal("expected error chunk to fail")
	}
}

func TestConsumeStreamInterruptedToolsAreNotReturned(t *testing.T) {
	tool := `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","function":{"name":"run","arguments":"{}"}}]}}]}` + "\n\n"
	_, calls, _, err := consumeStream(strings.NewReader(tool), nil)
	if !errors.Is(err, io.ErrUnexpectedEOF) || calls != nil {
		t.Fatalf("interrupted tool was returned: calls=%v err=%v", calls, err)
	}
	truncated := `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","function":{"name":"run","arguments":"{}"}}]},"finish_reason":"length"}]}` + "\n\n"
	_, calls, _, err = consumeStream(strings.NewReader(truncated), nil)
	if err == nil || calls != nil {
		t.Fatalf("truncated tool was returned: calls=%v err=%v", calls, err)
	}
}

func TestConsumeStreamObserverSeesUnrenderedOutput(t *testing.T) {
	payload := `{"choices":[{"delta":{"reasoning_content":"hidden thinking"}}]}`
	observed := ""
	_, _, _, err := consumeStream(strings.NewReader("data: "+payload+"\n\ndata: [DONE]\n\n"), nil, func(raw string) { observed = raw })
	if err != nil || observed != payload {
		t.Fatalf("observer lost reasoning: payload=%q err=%v", observed, err)
	}
}
