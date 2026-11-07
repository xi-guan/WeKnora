package service

import (
	"context"
	"slices"

	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
)

// keywordTopIDs must run before fusion: fuseWithRRF overwrites the scores of the hits it shares with these lists.
func keywordTopIDs(keywordLists [][]*types.IndexWithScore, n int) map[string]bool {
	if n <= 0 {
		return nil
	}
	top := make(map[string]bool)
	for id, rank := range bestRanks(keywordLists) {
		if rank <= n {
			top[id] = true
		}
	}
	return top
}

// keepKeywordTop cuts to MatchCount like HybridSearch, plus the keyword top hits that fused below the cut.
func keepKeywordTop(
	ctx context.Context, chunks []*types.IndexWithScore, keywordTop map[string]bool, params types.SearchParams,
) []*types.IndexWithScore {
	if params.KeywordReserve <= 0 || len(chunks) <= params.MatchCount {
		return chunks
	}
	// clip so the appends below cannot write over the tail being read
	kept := slices.Clip(chunks[:params.MatchCount])
	for _, c := range chunks[params.MatchCount:] {
		if keywordTop[c.ChunkID] {
			kept = append(kept, c)
		}
	}
	if extra := len(kept) - params.MatchCount; extra > 0 {
		logger.Infof(ctx, "Keyword top hits kept past the cut of %d: %d", params.MatchCount, extra)
	}
	return kept
}
