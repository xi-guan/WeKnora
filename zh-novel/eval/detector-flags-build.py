"""Item 20-1: every span the 2B detector flagged in 10c, 17-5 and 17-3, with the passages of its turn.

usage (repo root): uv run --no-project python zh-novel/eval/detector-flags-build.py
writes zh-novel/eval/detector-flags.jsonl; labels live in detector-flags-labels.json (key -> right/wrong + why), never overwritten here
"""
import json
import re

REPO = "/Users/xig/coaster/oss/WeKnora/"
OUT = REPO + "zh-novel/eval/detector-flags.jsonl"
FOOTER_SPANS = "资料里找不到依据的说法: "


def clean(text):
    # the quote-check footer and citation tags are added by code, not claims of the model
    text = re.split(r"\n*> ⚠ 原文核对", text)[0]
    return re.sub(r"<kb\b[^>]*/>", "", text).strip()


def turn(events):
    """final passages, and the draft before a number check with the passages it had (as lettuce-probe.py builds them)"""
    passages, seen, text, draft = [], set(), "", None
    for ev in events:
        rt, data = ev.get("response_type"), ev.get("data") or {}
        if rt == "tool_call":
            if draft is None and str(data.get("tool_call_id", "")).startswith("number_check"):
                draft = (text, list(passages))
            text = ""
        elif rt == "tool_result":
            for r in data.get("results") or []:
                if r.get("chunk_id") not in seen:
                    seen.add(r.get("chunk_id"))
                    passages.append(f"[{r.get('knowledge_title')}]\n{r.get('content')}")
        elif rt == "answer":
            text += ev.get("content") or ""
    return passages, draft


def results(kb, run):
    return {r["id"]: r for r in (json.loads(line) for line in open(f"{REPO}{kb}/runs/{run}/results.jsonl"))}


def span_rows(src, kb, run, row, kind, answer, passages, spans):
    base = {"src": src, "kb": kb, "run": run, "id": row["id"], "kind": kind, "verdict": row["verdict"],
            "question": row["question"], "answer": answer, "context": "\n\n".join(passages)}
    return [dict(base, key=f"{src}/{run}/{row['id']}/{kind}/{n}", span=s) for n, s in enumerate(spans)]


out, runs = [], {}
for rec in (json.loads(line) for line in open(REPO + "zh-novel/eval/lettuce-probe.jsonl")):
    if not rec["spans"]:
        continue
    row = runs.setdefault((rec["kb"], rec["run"]), results(rec["kb"], rec["run"]))[rec["id"]]
    passages, draft = turn(row["events"])
    if rec["kind"] == "draft":
        answer, passages = clean(draft[0]), draft[1]
    else:
        answer = clean(row["answer"])
    assert answer == rec["answer"], rec["id"]
    out += span_rows("10c", rec["kb"], rec["run"], row, rec["kind"], answer, passages, [s["text"] for s in rec["spans"]])

for kb, run in [("sweden-health", "20261012-190101"), ("sweden-health", "20261012-194042"), ("zh-novel", "20261012-192012")]:
    for row in results(kb, run).values():
        line = next((l for l in row["answer"].splitlines() if FOOTER_SPANS in l), None)
        if line:
            spans = re.findall(r'"(.*?)"', line.split(FOOTER_SPANS, 1)[1])
            out += span_rows("17-5", kb, run, row, "final", clean(row["answer"]), turn(row["events"])[0], spans)

for kb, run in [("sweden-health", "20261015-225331"), ("zh-novel", "20261015-230610")]:
    for row in results(kb, run).values():
        if row.get("judge_spans"):
            out += span_rows("17-3", kb, run, row, "final", clean(row["answer"]), turn(row["events"])[0], row["judge_spans"])

with open(OUT, "w") as f:
    for r in out:
        f.write(json.dumps(r, ensure_ascii=False) + "\n")
for src in ("10c", "17-5", "17-3"):
    sel = [r for r in out if r["src"] == src]
    print(f"{src}: {len(sel)} spans in {len({(r['run'], r['id'], r['kind']) for r in sel})} answers, "
          f"{sum(r['span'] not in r['answer'] for r in sel)} not verbatim in the answer")
