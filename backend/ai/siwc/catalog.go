package siwc

// CatalogModel is an entry returned by the Sign in with ChatGPT model catalog.
type CatalogModel struct {
	Slug        string `json:"slug"`
	DisplayName string `json:"display_name"`
	Visibility  string `json:"visibility"`
}

// Model is the subset of model metadata the uniTerm model picker needs.
type Model struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

// VisibleModels preserves the server's ordering and excludes models not
// intended to appear in a user-facing model picker.
func VisibleModels(catalog []CatalogModel) []Model {
	models := make([]Model, 0, len(catalog))
	for _, model := range catalog {
		if model.Visibility != "list" || model.Slug == "" {
			continue
		}
		models = append(models, Model{ID: model.Slug, DisplayName: model.DisplayName})
	}
	return models
}
