package service

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

// forty vector hits plus a hit only BM25 finds, ranked first there (the "Shingrix" case)
func keywordReserveLists() (vector, keyword [][]*types.IndexWithScore) {
	hits := make([]*types.IndexWithScore, 40)
	for i := range hits {
		hits[i] = &types.IndexWithScore{ChunkID: fmt.Sprintf("v%02d", i), Score: 0.9 - float64(i)*0.01}
	}
	words := []*types.IndexWithScore{{ChunkID: "kw-only", Score: 12}, {ChunkID: "v00", Score: 6}}
	return [][]*types.IndexWithScore{hits}, [][]*types.IndexWithScore{words}
}

func chunkIDs(hits []*types.IndexWithScore) []string {
	ids := make([]string, len(hits))
	for i, h := range hits {
		ids[i] = h.ChunkID
	}
	return ids
}

func TestKeepKeywordTop_KeepsKeywordOnlyHitBelowTheCut(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	vector, keyword := keywordReserveLists()

	top := keywordTopIDs(keyword, 10)
	fused := fuseOrDeduplicate(ctx, vector, keyword, nil)
	require.Greater(t, slices.Index(chunkIDs(fused), "kw-only"), 29, "fusion alone ranks it below a cut at 30")
	before := chunkIDs(fused)

	got := keepKeywordTop(ctx, fused, top, types.SearchParams{MatchCount: 30, KeywordReserve: 10})
	require.Len(t, got, 31)
	require.Equal(t, before[:30], chunkIDs(got[:30]), "the fused top 30 stays as it was")
	require.Equal(t, "kw-only", got[30].ChunkID)
	require.Equal(t, before, chunkIDs(fused), "the input list is not overwritten")
}

func TestKeepKeywordTop_WithoutReserveLeavesTheListToTheCaller(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	vector, keyword := keywordReserveLists()
	fused := fuseOrDeduplicate(ctx, vector, keyword, nil)

	got := keepKeywordTop(ctx, fused, keywordTopIDs(keyword, 0), types.SearchParams{MatchCount: 30})
	require.Equal(t, chunkIDs(fused), chunkIDs(got))
}

func TestKeepKeywordTop_HitInsideTheCutIsNotRepeated(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	vector, _ := keywordReserveLists()
	keyword := [][]*types.IndexWithScore{{{ChunkID: "v01", Score: 9}}}
	top := keywordTopIDs(keyword, 10)
	fused := fuseOrDeduplicate(ctx, vector, keyword, nil)

	got := keepKeywordTop(ctx, fused, top, types.SearchParams{MatchCount: 30, KeywordReserve: 10})
	require.Len(t, got, 30)
}

func TestKeywordTopIDs_StopsAtN(t *testing.T) {
	t.Parallel()
	list := make([]*types.IndexWithScore, 12)
	for i := range list {
		list[i] = &types.IndexWithScore{ChunkID: fmt.Sprintf("k%02d", i), Score: float64(20 - i)}
	}
	top := keywordTopIDs([][]*types.IndexWithScore{list}, 10)
	require.Len(t, top, 10)
	require.True(t, top["k09"])
	require.False(t, top["k10"])
}
