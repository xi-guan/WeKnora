package handler

import "github.com/Tencent/WeKnora/internal/types"

// China-only services this fork does not offer; the code stays registered so upstream merges cleanly and saved rows still resolve
var hiddenWebSearchTypes = map[string]bool{"baidu": true, "zhipu": true}

var hiddenVectorStoreTypes = map[string]bool{"doris": true, "tencent_vectordb": true}

func visibleWebSearchTypes(in []types.WebSearchProviderTypeInfo) []types.WebSearchProviderTypeInfo {
	out := make([]types.WebSearchProviderTypeInfo, 0, len(in))
	for _, p := range in {
		if !hiddenWebSearchTypes[p.ID] {
			out = append(out, p)
		}
	}
	return out
}

func visibleVectorStoreTypes(in []types.VectorStoreTypeInfo) []types.VectorStoreTypeInfo {
	out := make([]types.VectorStoreTypeInfo, 0, len(in))
	for _, s := range in {
		if !hiddenVectorStoreTypes[s.Type] {
			out = append(out, s)
		}
	}
	return out
}
