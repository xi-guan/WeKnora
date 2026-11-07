package chatpipeline

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
)

func TestSearchReservesKeywordHitsOnlyForTheRerank(t *testing.T) {
	tests := []struct {
		name  string
		model string
		want  int
	}{
		{name: "with a rerank model", model: "rerank-1", want: types.KeywordReserveForRerank},
		{name: "without one", model: "", want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &recordingSearchKnowledgeBaseService{}
			plugin := &PluginSearch{knowledgeBaseService: svc}
			cm := &types.ChatManage{
				PipelineRequest: types.PipelineRequest{
					SearchTargets: types.SearchTargets{
						{Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "kb-1"},
						{Type: types.SearchTargetTypeKnowledge, KnowledgeBaseID: "kb-1", KnowledgeIDs: []string{"d1"}},
					},
					EmbeddingTopK: 10,
					RerankModelID: tt.model,
				},
				PipelineState: types.PipelineState{RewriteQuery: "q"},
			}
			if err := plugin.OnEvent(context.Background(), types.CHUNK_SEARCH, cm, func() *PluginError {
				return nil
			}); err != nil {
				t.Fatalf("OnEvent: %v", err)
			}
			if len(svc.params) != 2 {
				t.Fatalf("expected a combined and a per-document search, got %d", len(svc.params))
			}
			for _, p := range svc.params {
				if p.KeywordReserve != tt.want {
					t.Fatalf("KeywordReserve = %d, want %d", p.KeywordReserve, tt.want)
				}
			}
		})
	}
}
