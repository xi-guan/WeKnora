package tools

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	"github.com/Tencent/WeKnora/internal/config"
	"github.com/Tencent/WeKnora/internal/models/rerank"
	"github.com/Tencent/WeKnora/internal/types"
)

type paramsRecordingKBService struct {
	stubKnowledgeBaseService
	mu     sync.Mutex
	params []types.SearchParams
}

func (s *paramsRecordingKBService) HybridSearch(
	_ context.Context, _ string, params types.SearchParams,
) ([]*types.SearchResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.params = append(s.params, params)
	return nil, nil
}

// without a rerank the extra keyword hits would only crowd the MMR pick, so they are asked for only with one
func TestSearchKnowledgeReservesKeywordHitsOnlyForTheRerank(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		model rerank.Reranker
		want  int
	}{
		{name: "with a rerank model", model: &stubReranker{}, want: types.KeywordReserveForRerank},
		{name: "without one", model: nil, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc := &paramsRecordingKBService{}
			tool := NewSearchKnowledgeTool(
				svc, nil, nil,
				types.SearchTargets{
					{Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "kb-1", TenantID: 1},
					{Type: types.SearchTargetTypeKnowledge, KnowledgeBaseID: "kb-1", KnowledgeIDs: []string{"d1"}, TenantID: 1},
				},
				tt.model,
				&config.Config{Conversation: &config.ConversationConfig{}},
			)
			if _, err := tool.Execute(context.Background(), json.RawMessage(`{"query":"Shingrix"}`)); err != nil {
				t.Fatalf("Execute: %v", err)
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
