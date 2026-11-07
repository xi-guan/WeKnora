package types

// KeywordReserveForRerank is how many keyword top hits a search keeps past its fused top-k cut.
const KeywordReserveForRerank = 10

// KeywordReserveFor asks for the reserve only when a rerank follows: weighted RRF puts a hit only BM25 finds below vector rank 30.
func KeywordReserveFor(reranked bool) int {
	if reranked {
		return KeywordReserveForRerank
	}
	return 0
}
