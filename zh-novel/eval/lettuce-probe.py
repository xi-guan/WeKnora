"""Part 7 step 10c: run the LettuceDetect 2B span detector (served by oMLX) on saved answers. Never prints the key.

usage (from the repo root, the key comes from .env): uv run --env-file .env zh-novel/eval/lettuce-probe.py [--list]
--list only builds the cases and prints them, no model calls.
"""
import json
import os
import re
import sys
import time
import urllib.request

BASE = "http://localhost:8200/v1"
MODEL = os.environ.get("LETTUCE_MODEL", "lettucedect-v2-qwen-2b")
REPO = "/Users/xig/coaster/oss/WeKnora/"
OUT = REPO + "zh-novel/eval/lettuce-probe.jsonl"

# every answer of one full run per KB, plus the known guesses and misreads from the other runs in a range
FULL = [("sweden-health", "20261009-001823"), ("zh-novel", "20261009-003008")]
TARGETS = [("sweden-health", "20261008-152622", "20261009-004045", {"q043"}),
           ("zh-novel", "20261006-140441", "20261009-003008", {"z014", "z015", "fb-a9942e43", "fb-ce9da709"})]

# verbatim from the model card: the model expects the prompt it was trained on
SYSTEM = """You are an expert annotator who identifies hallucinated spans in a generated answer with respect to a given context (the only trusted evidence). A hallucinated span is a substring of the answer that is not supported by the context. Spans consistent with the context are not hallucinations.

Quote each hallucinated span verbatim from the answer and classify it into exactly one category and one subcategory.

Categories (the kinds of unsupported span):
- contradiction: conflicts with the context (a wrong value, number, date, name, or relationship)
- fabricated_reference: an entity, name, identifier, or section that is absent from the context
- unsupported_addition: a claim, detail, or behavior the context never states

Subcategories:
- entity: a wrong or invented name, entity, or object
- temporal: an incorrect date, time, duration, or ordering
- numerical: an incorrect number, quantity, or amount
- value: a wrong value, setting, or attribute value
- relational: an incorrect relationship or association between things
- identifier: an invented identifier or name not found in the context
- section: a reference to a section, part, or location that does not exist
- attribute: an invented or incorrect attribute or property
- claim: an added factual claim the context does not support
- behavior: an added or changed action or behavior the context never states
- elaboration: extra detail or elaboration beyond what the context supports
- subjective: an unsupported subjective or evaluative statement
- unspecified: unsupported, with no more specific subtype

Reply with ONLY a JSON object (no markdown, no code fences): {"hallucinated_spans": [{"text": "...", "category": "...", "subcategory": "..."}]}. If nothing is unsupported, reply {"hallucinated_spans": []}."""


def clean(text):
    # the quote-check footer and citation tags are added by code, not claims of the model
    text = re.split(r"\n*> ⚠ 原文核对", text)[0]
    return re.sub(r"<kb\b[^>]*/>", "", text).strip()


def cases_of(kb, run, row):
    """the final answer with every passage of the turn; the draft before a number check with the passages it had"""
    passages, seen, text, draft = [], set(), "", None
    for ev in row["events"]:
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
    base = {"kb": kb, "run": run, "id": row["id"], "verdict": row["verdict"], "question": row["question"]}
    out = [dict(base, kind="final", answer=clean(row["answer"]), context="\n\n".join(passages))]
    if draft and clean(draft[0]):
        out.append(dict(base, kind="draft", answer=clean(draft[0]), context="\n\n".join(draft[1])))
    return out


def rows(kb, run):
    for line in open(f"{REPO}{kb}/runs/{run}/results.jsonl"):
        yield json.loads(line)


def build():
    cases = []
    for kb, run in FULL:
        for row in rows(kb, run):
            cases += cases_of(kb, run, row)
    full = {r for _, r in FULL}
    for kb, first, last, ids in TARGETS:
        for run in sorted(os.listdir(f"{REPO}{kb}/runs")):
            if first <= run <= last and run not in full and os.path.exists(f"{REPO}{kb}/runs/{run}/results.jsonl"):
                cases += [c for row in rows(kb, run) if row["id"] in ids for c in cases_of(kb, run, row)]
    return cases


def call(path, body=None):
    req = urllib.request.Request(BASE + path, json.dumps(body).encode() if body else None, {
        "Content-Type": "application/json", "Authorization": "Bearer " + os.environ["OMLX_API_KEY"]})
    with urllib.request.urlopen(req, timeout=600) as resp:
        return json.load(resp)


def detect(question, context, answer):
    user = f"User request: {question}\n\n{context}\n\nAnswer to verify:\n{answer}"
    body = {"model": MODEL, "temperature": 0, "max_tokens": 1024, "chat_template_kwargs": {"enable_thinking": False},
            "messages": [{"role": "system", "content": SYSTEM}, {"role": "user", "content": user}]}
    start = time.time()
    out = call("/chat/completions", body)
    seconds = round(time.time() - start, 1)
    reply = out["choices"][0]["message"].get("content") or ""
    try:
        spans = json.JSONDecoder().raw_decode(reply[reply.index("{"):])[0]["hallucinated_spans"]
    except (ValueError, KeyError, TypeError):
        spans = None
    return spans, reply, seconds, (out.get("usage") or {}).get("prompt_tokens")


cases = build()
if "--list" in sys.argv:
    for c in cases:
        print(f"{c['kb'][:2]} {c['run']} {c['id']:12} {c['kind']:5} {c['verdict']:10} ctx {len(c['context']):6} "
              f"{c['answer'][:150]!r}")
    print(len(cases), "cases")
    sys.exit()

ids = [m["id"] for m in call("/models")["data"]]
if MODEL not in ids:
    sys.exit(f"{MODEL} not served by oMLX; served: {ids} (set LETTUCE_MODEL)")

# the model card's own example must flag "2 million" before the real cases mean anything
spans, reply, seconds, _ = detect("What is the capital of France? What is its population?",
                                  "France is a country in Europe. Its capital is Paris.",
                                  "The capital of France is Paris. Its population is 2 million.")
print(f"smoke {seconds}s {reply!r}", flush=True)

with open(OUT, "w") as f:
    for c in cases:
        spans, reply, seconds, tokens = detect(c["question"], c["context"], c["answer"])
        rec = {k: c[k] for k in ("kb", "run", "id", "kind", "verdict", "question", "answer")}
        rec.update(seconds=seconds, prompt_tokens=tokens, spans=spans, reply=None if spans is not None else reply)
        f.write(json.dumps(rec, ensure_ascii=False) + "\n")
        shown = [s.get("text", "")[:60] for s in spans] if spans is not None else ["PARSE FAIL " + reply[:80]]
        print(f"{c['kb'][:2]} {c['run']} {c['id']:12} {c['kind']:5} {c['verdict']:10} {seconds:5}s "
              f"{tokens}tok {shown}", flush=True)

recs = [json.loads(line) for line in open(OUT)]
for kind in ("final", "draft"):
    for kb in ("sweden-health", "zh-novel"):
        sel = [r for r in recs if r["kind"] == kind and r["kb"] == kb]
        if sel:
            flagged = sum(1 for r in sel if r["spans"])
            print(f"{kb} {kind}: {flagged} of {len(sel)} flagged, mean {sum(r['seconds'] for r in sel) / len(sel):.1f}s")
