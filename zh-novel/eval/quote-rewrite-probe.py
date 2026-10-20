"""TASKS 15-2: ask the chat model to rewrite saved answers with a verbatim quote per claim, dropping claims no passage states.
Never prints the key.

usage (from the repo root, the key comes from .env): uv run --env-file .env zh-novel/eval/quote-rewrite-probe.py [--list]
--list only builds the cases and prints them, no model calls.
"""
import json
import os
import re
import sys
import time
import urllib.request
from concurrent.futures import ThreadPoolExecutor

BASE = "http://localhost:8200/v1"
MODEL = os.environ.get("CHAT_MODEL", "Qwen3.6-35B-A3B-oQ4e-mtp")
REPO = "/Users/xig/coaster/oss/WeKnora/"
OUT = REPO + "zh-novel/eval/quote-rewrite-probe.jsonl"
RUNS = [("sweden-health", "20261009-201434"), ("zh-novel", "20261009-202451")]

# the quote rule of grounding_prompt.go, so the rewrite is asked for what the agent was already asked for
SYSTEM = ("Answer only from the retrieved knowledge base passages. Back each claim taken from a knowledge base with the "
          "supporting words copied verbatim from a retrieved passage inside 「」, keeping the original punctuation and "
          "marking omissions with …. The system checks every 「」 quote against this turn's retrieved text and flags "
          "quotes it cannot find and claims without one.")

# worded like groundingCheckContext in grounding_check.go; the trigger here is a missing quote, not a detector span
REWRITE = ("<quote_check>\nThis is an automatic check by the system; the user does not see it. Parts of your answer "
           "carry no verbatim quote from a retrieved passage. Keep a part only when a passage states it, also in other "
           "words, or when you computed it from what a passage or the question states and you show how; back each kept "
           "part with the supporting words copied verbatim inside 「」. Remove every other part and say the knowledge "
           "base does not state it. Then write your complete answer to the user's question again, in the language of "
           "your answer, without mentioning this check.\n</quote_check>")

quote_re = re.compile(r"「([^「」]+)」|“([^“”]+)”|\"([^\"\n]+)\"")
omission_re = re.compile(r"…+|\.{3,}")


def clean(text):
    # the quote-check footer and citation tags are added by code, not claims of the model
    text = re.split(r"\n*> ⚠ 原文核对", text)[0]
    return re.sub(r"<kb\b[^>]*/>", "", text).strip()


def key(s):
    # quoteKey in quote_check.go: punctuation and spacing fold into one separator
    s = s.replace("*", "")
    return " ".join(w for w in re.split(r"[\W_]+", s.lower()) if w)


def letters(s):
    return sum(1 for ch in s if ch.isalnum())


def quotes(s):
    out = []
    for m in quote_re.finditer(re.sub(r"<[^>]*>", "", s)):
        if m.group(1):
            out.append(m.group(1))
        elif letters((m.group(2) or "") + (m.group(3) or "")) >= 5:
            out.append((m.group(2) or "") + (m.group(3) or ""))
    return out


def missing_quotes(answer, context):
    hay = key(context)
    return [q for q in quotes(answer) if any(key(p) and key(p) not in hay for p in omission_re.split(q))]


def has(fact, answer):
    # eval.py norm() and has()
    def norm(s):
        s = re.sub(r"(?<=\d)[   ](?=\d{3}\b)", "", s.lower().replace("*", "").replace("×", "x"))
        return re.sub(r"[–—−]", "-", s)
    return any(norm(f) in norm(answer) for f in (fact if isinstance(fact, list) else [fact]))


def cases():
    out = []
    for kb, run in RUNS:
        for line in open(f"{REPO}{kb}/runs/{run}/results.jsonl"):
            row = json.loads(line)
            passages, seen = [], set()
            for ev in row["events"]:
                if ev.get("response_type") == "tool_result":
                    for r in (ev.get("data") or {}).get("results") or []:
                        if r.get("chunk_id") not in seen:
                            seen.add(r.get("chunk_id"))
                            passages.append(f"[{r.get('knowledge_title')}]\n{r.get('content')}")
            footer = row["answer"].split("原文核对", 1)[1] if "原文核对" in row["answer"] else ""
            trigger = "no-quote" if "没有附任何原文引用" in footer else "some-unquoted" if "没有附原文引用的段落" in footer else "none"
            out.append({"kb": kb, "run": run, "id": row["id"], "verdict": row["verdict"], "question": row["question"],
                        "facts": row.get("facts") or [], "trigger": trigger, "answer": clean(row["answer"]),
                        "context": "\n\n".join(passages)})
    return out


def call(path, body=None):
    req = urllib.request.Request(BASE + path, json.dumps(body).encode() if body else None, {
        "Content-Type": "application/json", "Authorization": "Bearer " + os.environ["OMLX_API_KEY"]})
    with urllib.request.urlopen(req, timeout=600) as resp:
        return json.load(resp)


def rewrite(c):
    # thinking stays off as in builtin-omlx-chat (thinking_control none sends nothing); 0.5 is both test agents' temperature
    body = {"model": MODEL, "temperature": 0.5, "max_tokens": 4096, "messages": [
        {"role": "system", "content": SYSTEM},
        {"role": "user", "content": f"{c['question']}\n\n<retrieved_passages>\n{c['context']}\n</retrieved_passages>"},
        {"role": "assistant", "content": c["answer"]},
        {"role": "user", "content": REWRITE}]}
    start = time.time()
    rec = {k: c[k] for k in ("kb", "run", "id", "verdict", "trigger", "question", "answer")}
    try:
        out = call("/chat/completions", body)
    except OSError as err:  # one timeout must not lose the other cases
        return dict(rec, error=str(err), seconds=round(time.time() - start, 1))
    text = clean(out["choices"][0]["message"].get("content") or "")
    rec.update(rewrite=text, seconds=round(time.time() - start, 1),
               facts_before=sum(has(f, c["answer"]) for f in c["facts"]),
               facts_after=sum(has(f, text) for f in c["facts"]), facts=len(c["facts"]),
               quotes_before=len(quotes(c["answer"])), quotes_after=len(quotes(text)),
               quotes_missing_after=missing_quotes(text, c["context"]))
    return rec


all_cases = cases()
if "--list" in sys.argv:
    for c in all_cases:
        print(f"{c['kb'][:2]} {c['id']:12} {c['verdict']:10} {c['trigger']:13} facts {len(c['facts'])} "
              f"quotes {len(quotes(c['answer'])):2} ctx {len(c['context']):6} {c['answer'][:70]!r}")
    print(len(all_cases), "cases")
    sys.exit()

if MODEL not in [m["id"] for m in call("/models")["data"]]:
    sys.exit(f"{MODEL} not served by oMLX (set CHAT_MODEL)")

# 3 at a time: builtin-omlx-chat's max_concurrency
with ThreadPoolExecutor(3) as pool, open(OUT, "w") as f:
    for rec in pool.map(rewrite, all_cases):
        f.write(json.dumps(rec, ensure_ascii=False) + "\n")
        f.flush()
        if "error" in rec:
            print(f"{rec['kb'][:2]} {rec['id']:12} ERROR {rec['error']}", flush=True)
            continue
        print(f"{rec['kb'][:2]} {rec['id']:12} {rec['verdict']:10} {rec['trigger']:13} {rec['seconds']:5}s "
              f"facts {rec['facts_before']}→{rec['facts_after']}/{rec['facts']} quotes {rec['quotes_before']}→"
              f"{rec['quotes_after']} not found {len(rec['quotes_missing_after'])}", flush=True)

recs = [r for r in map(json.loads, open(OUT)) if "error" not in r]
for trigger in ("no-quote", "some-unquoted", "none"):
    sel = [r for r in recs if r["verdict"] == "pass" and r["trigger"] == trigger]
    lost = [r["id"] for r in sel if r["facts_after"] < r["facts"]]
    print(f"pass answers, trigger {trigger}: {len(sel)}, lost a fact {len(lost)} {lost}")
print(f"mean {sum(r['seconds'] for r in recs) / len(recs):.1f}s per rewrite; read the out-of-scope ones in {OUT}")
