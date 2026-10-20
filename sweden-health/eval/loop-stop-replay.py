# usage: python3 sweden-health/eval/loop-stop-replay.py [RUN_GLOB]
# item 16 step 1: replays "stop after N rounds in a row that found nothing new" and the 9-round cap on recorded runs
import glob, json, sys
from collections import Counter

REPO = "/Users/xig/coaster/oss/WeKnora/"
CHECK_IDS = ("grounding_check", "number_check", "quote_check")
CAP = 9
pattern = sys.argv[1] if len(sys.argv) > 1 else "2026101*"


def rounds(events):
    # a round starts at a tool call after a result or text; a sequential round splits in two, which only lengthens streaks
    out, cur, prev = [], None, None
    for e in events:
        t, d = e.get("response_type"), e.get("data") or {}
        if t == "tool_call":
            if cur is None or prev in ("tool_result", "answer", "thinking"):
                cur = {"ids": [], "results": []}
                out.append(cur)
            cur["ids"].append(str(d.get("tool_call_id", "")))
        elif t == "tool_result" and cur is not None:
            cur["results"].append(d)
        if t in ("tool_call", "tool_result", "answer", "thinking"):
            prev = t
    return out


def units(d, passages_only):
    # what a result brought: passages always, listed documents only when passages_only is off
    if not d.get("success", True):
        return set()
    name = d.get("tool_name")
    if name == "search_knowledge":
        return {("chunk", r.get("chunk_id")) for r in d.get("results") or []}
    if name == "read_document":
        off, n = d.get("offset") or 0, d.get("fetched_chunks") or 0
        return {("read", d.get("knowledge_id"), i) for i in range(off, off + n)}
    if name == "list_documents" and not passages_only:
        return {("doc", x.get("knowledge_id")) for x in d.get("documents") or []}
    return set()


def replay(r, streak_stop, passages_only):
    # returns (model rounds, round at which the rule stops the turn or None)
    seen, streak, model_rounds = set(), 0, 0
    for rd in rounds(r.get("events", [])):
        new = set().union(*(units(d, passages_only) for d in rd["results"])) - seen if rd["results"] else set()
        seen |= new
        if any(i.startswith("forced_search") for i in rd["ids"]) or any(i.startswith(CHECK_IDS) for i in rd["ids"]):
            continue  # system rounds: their passages count as seen, they are no model search
        model_rounds += 1
        streak = 0 if new else streak + 1
        if streak >= streak_stop:
            return model_rounds, model_rounds
    return model_rounds, None


files = sorted(glob.glob(f"{REPO}sweden-health/runs/{pattern}/results.jsonl") + glob.glob(f"{REPO}zh-novel/runs/{pattern}/results.jsonl"))
answers = [(f.split("/runs/")[1][:15], r) for f in files for r in map(json.loads, open(f)) if r.get("events")]
print(f"{len(answers)} answers in {len(files)} runs; model rounds exclude the forced search and check rounds")
for passages_only in (False, True):
    for n in (1, 2, 3):
        hit = Counter()
        cut_pass = []
        for run, r in answers:
            total, stop = replay(r, 99, passages_only)[0], replay(r, n, passages_only)[1]
            if stop is not None:
                hit[r["verdict"] == "pass"] += 1
                if r["verdict"] == "pass" and stop < total:
                    cut_pass.append(f"{run} {r['id']} stop {stop}/{total}")
        label = "passages only" if passages_only else "passages + listed documents"
        print(f"\n{label}, stop after {n} round(s) with nothing new: fires on {hit[True]} pass, {hit[False]} other answers")
        print(f"  pass answers that would lose later rounds: {len(cut_pass)}")
        for c in cut_pass[:20]:
            print("   ", c)

dist = Counter()
over = []
for run, r in answers:
    total, _ = replay(r, 99, False)
    dist[(r["verdict"] == "pass", total)] += 1
    if total > CAP:
        over.append(f"{run} {r['id']} {r['verdict']} {total}")
print("\nmodel rounds, pass:", sorted((k[1], v) for k, v in dist.items() if k[0]))
print("model rounds, other:", sorted((k[1], v) for k, v in dist.items() if not k[0]))
print(f"over the {CAP}-round cap:", over)
