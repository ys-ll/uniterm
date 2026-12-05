package copilot

import (
	"testing"
)

func TestSummarizeModelsFiltersDisabledAndEndpointless(t *testing.T) {
	body := []byte(`{"data":[
		{"id":"gpt-4o-mini","name":"GPT-4o mini","policy":{"state":"enabled"}},
		{"id":"claude-haiku-4.5","name":"Claude Haiku 4.5","policy":{"state":"enabled"},"supported_endpoints":["/chat/completions","/v1/messages"]},
		{"id":"gpt-5.6-sol","name":"GPT-5.6 Sol","policy":{"state":"enabled"},"supported_endpoints":["/responses"]},
		{"id":"claude-x","name":"Claude X","policy":{"state":"disabled"}},
		{"id":"auto","name":"auto"},
		{"id":"","name":"empty"}
	]}`)
	models, err := SummarizeModels(body)
	if err != nil {
		t.Fatalf("SummarizeModels failed: %v", err)
	}
	if len(models) != 2 {
		t.Fatalf("expected 2 usable models, got %+v", models)
	}
	if models[0].ID != "gpt-4o-mini" || models[1].ID != "claude-haiku-4.5" {
		t.Fatalf("unexpected models: %+v", models)
	}
}
