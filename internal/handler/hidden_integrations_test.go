package handler

import (
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
)

// the settings forms must not offer a China-only search provider or vector store
func TestVisibleTypesDropHiddenOnes(t *testing.T) {
	search := map[string]bool{}
	for _, p := range visibleWebSearchTypes(types.GetWebSearchProviderTypes()) {
		search[p.ID] = true
	}
	for id := range hiddenWebSearchTypes {
		if search[id] {
			t.Errorf("hidden web search provider %q is offered", id)
		}
	}
	if !search["brave"] {
		t.Error("visibleWebSearchTypes dropped brave; the filter is too wide")
	}

	stores := map[string]bool{}
	for _, s := range visibleVectorStoreTypes(types.GetVectorStoreTypes()) {
		stores[s.Type] = true
	}
	for typ := range hiddenVectorStoreTypes {
		if stores[typ] {
			t.Errorf("hidden vector store %q is offered", typ)
		}
	}
	if !stores["elasticsearch"] {
		t.Error("visibleVectorStoreTypes dropped elasticsearch; the filter is too wide")
	}
}

// a typo in the hidden lists would hide nothing, so every entry must name a type upstream lists
func TestHiddenTypesExist(t *testing.T) {
	search := map[string]bool{}
	for _, p := range types.GetWebSearchProviderTypes() {
		search[p.ID] = true
	}
	for id := range hiddenWebSearchTypes {
		if !search[id] {
			t.Errorf("hidden web search provider %q is not a known type", id)
		}
	}
	stores := map[string]bool{}
	for _, s := range types.GetVectorStoreTypes() {
		stores[s.Type] = true
	}
	for typ := range hiddenVectorStoreTypes {
		if !stores[typ] {
			t.Errorf("hidden vector store %q is not a known type", typ)
		}
	}
}
