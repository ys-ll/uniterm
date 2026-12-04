package siwc

import (
	"reflect"
	"testing"
)

func TestVisibleModelsOnlyReturnsListedModelsInServerOrder(t *testing.T) {
	models := []CatalogModel{
		{Slug: "hidden-model", DisplayName: "Hidden", Visibility: "private"},
		{Slug: "gpt-next", DisplayName: "GPT Next", Visibility: "list"},
		{Slug: "gpt-fast", DisplayName: "GPT Fast", Visibility: "list"},
	}

	got := VisibleModels(models)
	want := []Model{{ID: "gpt-next", DisplayName: "GPT Next"}, {ID: "gpt-fast", DisplayName: "GPT Fast"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("VisibleModels() = %#v, want %#v", got, want)
	}
}

func TestVisibleModelsSkipsEntriesWithoutSlug(t *testing.T) {
	got := VisibleModels([]CatalogModel{{DisplayName: "No slug", Visibility: "list"}})
	if len(got) != 0 {
		t.Fatalf("VisibleModels() returned %d models for an entry without a slug", len(got))
	}
}
