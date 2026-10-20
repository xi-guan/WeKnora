# /// script
# requires-python = ">=3.12"
# dependencies = ["pyyaml"]
# ///
"""Replay the searches an eval run's agent sent, without the answer model, and check which facts come back.

usage: uv run sweden-health/replay_search.py --kb KB_ID RUN_DIR [--only q001,q007] [--rerank-model MODEL_ID] [--threshold 0.3]

Minutes instead of the full eval for retrieval changes (rerank model, index text): same queries every time, so no reruns.
It goes through the hybrid-search API, which reranks up to 50 fused candidates where the agent's tool reranks 30.
"""

import argparse
import json
import subprocess
import sys
import tempfile
import time
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import eval as ev  # noqa: E402

# conversation settings in config/config.yaml, as the agent's search_knowledge tool reads them
SEARCH = {"match_count": 30, "vector_threshold": 0.2, "keyword_threshold": 0.3}


def search(kb, query, limit, rerank_model, threshold):
    body = {**SEARCH, "query_text": query, "rerank": {"threshold": threshold, "top_k": limit,
                                                      **({"model_id": rerank_model} if rerank_model else {})}}
    with tempfile.NamedTemporaryFile("w", suffix=".json") as f:
        json.dump(body, f)
        f.flush()
        p = subprocess.run([str(ev.CLI), "api", f"/api/v1/knowledge-bases/{kb}/hybrid-search", "-X", "POST", "--input", f.name],
                           capture_output=True, text=True)
    if p.returncode != 0:
        raise RuntimeError(p.stderr.strip() or p.stdout.strip())
    data = json.loads(p.stdout)["data"]
    return data["data"] or [], data["meta"].get("rerank") or {}


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("run", type=Path, help="eval run dir whose search queries are replayed")
    ap.add_argument("--kb", required=True)
    ap.add_argument("--only", help="comma-separated question ids")
    ap.add_argument("--rerank-model", help="rerank model id; default is the tenant's")
    ap.add_argument("--threshold", type=float, default=0.3, help="rerank score cut; jina scores sit lower than Qwen3's")
    args = ap.parse_args()

    only = set(args.only.split(",")) if args.only else None
    rows = [json.loads(line) for line in (args.run / "results.jsonl").read_text().splitlines() if line.strip()]
    rows = [r for r in rows if r["facts"] and (not only or r["id"] in only)]
    total, same, kept, secs, lines, ranks = 0, 0, [], [], [], []
    scores, fact_tops = [], []  # every kept score; per fact, the highest score of a row holding it
    for r in rows:
        texts, best, top = [], {}, {}
        for call in r["tool_calls"]:
            arguments = call.get("arguments") or {}
            if call["tool"] != "search_knowledge" or not arguments.get("query"):
                continue
            start = time.time()
            hits, rerank = search(args.kb, arguments["query"], ev_limit(arguments), args.rerank_model, args.threshold)
            secs.append(time.time() - start)
            kept.append(rerank.get("result_count", len(hits)))
            texts += [h.get("content") or "" for h in hits]
            scores += [model_score(h) for h in hits if model_score(h) is not None]
            # "found somewhere in the results" saturates; the rank of the first row holding a fact tells rerankers apart
            for j, f in enumerate(r["facts"]):
                rank = next((i + 1 for i, h in enumerate(hits) if ev.has(f, h.get("content") or "")), None)
                if rank and rank < best.get(j, 99):
                    best[j] = rank
                for h in hits:
                    if model_score(h) is not None and ev.has(f, h.get("content") or ""):
                        top[j] = max(top.get(j, 0), model_score(h))
        read = [f for f in r["facts"] if ev.has(f, "\n".join(texts))]
        ranks += [best.get(j) for j in range(len(r["facts"]))]
        fact_tops += [(top[j], r["id"], f) for j, f in enumerate(r["facts"]) if j in top]
        before = r.get("facts_read", [])
        total += 1
        same += read == before
        mark = "" if read == before else ("  ✓ more" if len(read) > len(before) else "  ✗ less" if len(read) < len(before) else "  ⚠ other")
        lines.append(f"{r['id']:<12} {len(before)}/{len(r['facts'])} → {len(read)}/{len(r['facts'])}"
                     f"  ranks {' '.join(str(best.get(j, '-')) for j in range(len(r['facts'])))}{mark}")
        print(lines[-1], flush=True)
    print(f"\nquestions {total}, facts read unchanged {same}")
    hit = [x for x in ranks if x]
    print(f"facts {len(ranks)}: rank 1 {sum(x == 1 for x in hit)}, top 3 {sum(x <= 3 for x in hit)}, top 10 {sum(x <= 10 for x in hit)}, "
          f"not found {len(ranks) - len(hit)}, mean rank when found {sum(hit) / max(len(hit), 1):.2f}")
    print(f"searches {len(secs)}, seconds per search {sum(secs) / max(len(secs), 1):.1f}, results kept per search {sum(kept) / max(len(kept), 1):.1f}")
    # what a higher cut would do: a fact is lost when no row holding it scores at the cut
    print("lowest fact scores:", ", ".join(f"{s:.3f} {q}" for s, q, _ in sorted(fact_tops, key=lambda t: t[0])[:5]))
    for cut in (0.01, 0.05, 0.1, 0.2, 0.3, 0.5):
        print(f"cut {cut}: facts lost {sum(s < cut for s, _, _ in fact_tops)}, results kept per search "
              f"{sum(s >= cut for s in scores) / max(len(secs), 1):.1f}")


def model_score(hit):
    # the cut applies to the model's own score; `score` blends it with the retrieval score, and context rows have none
    s = (hit.get("metadata") or {}).get("model_score")
    return float(s) if s else None


def ev_limit(arguments):
    # the tool's default and cap, search_knowledge.go
    return min(int(arguments.get("limit") or 10), 30)


if __name__ == "__main__":
    main()
