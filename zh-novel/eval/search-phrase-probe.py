# /// script
# requires-python = ">=3.12"
# dependencies = ["pyyaml"]
# ///
"""Part 7 step 5a: does searching with omlx-written phrases put more facts in front of the model? Never prints the key.

usage (from the repo root, the key comes from .env): uv run --env-file .env zh-novel/eval/search-phrase-probe.py

Per question, facts found in the text of plain searches (top 10 each):
  glued    previous user message + question, what forced search sends today
  phrases  each phrase the model wrote
  both     the question alone + each phrase
"""
import json
import os
import re
import sys
import time
import urllib.request

sys.path.insert(0, "/Users/xig/coaster/oss/WeKnora/sweden-health")
from eval import cli, has  # noqa: E402

URL = "http://localhost:8200/v1/chat/completions"
MODEL = "Qwen3.6-35B-A3B-oQ4e-mtp"
OUT = "/tmp/search-phrase-probe.jsonl"
SETS = [("novel", "2aecccb5-a9e9-472a-bfeb-406ccf809ec9", "/Users/xig/coaster/oss/WeKnora/zh-novel/runs/20261006-162301"),
        ("swedish", "66d50704-eb7c-4a86-86ac-81456523249c", "/Users/xig/coaster/oss/WeKnora/sweden-health/runs/20261006-144303")]

PROMPT = """Write search queries for a knowledge base search engine, to find the passages that answer the user's latest message.

Rules:
- 2 to 3 queries, one per line, nothing else.
- Write them in the language of the user's message.
- Each query must stand alone: replace words like "this", "he" or "that" with the names they refer to in the earlier messages.
- Use the words the source text itself would likely contain, not the wording of the question.
- If the message asks about several things or a list, give one query per thing or part.

Earlier messages from the user:
{earlier}

Latest message:
{question}"""


def phrases(question, earlier):
    body = {"model": MODEL, "temperature": 0, "max_tokens": 512, "chat_template_kwargs": {"enable_thinking": False},
            "messages": [{"role": "user", "content": PROMPT.format(earlier="\n".join(earlier) or "(none)", question=question)}]}
    req = urllib.request.Request(URL, json.dumps(body).encode(), {
        "Content-Type": "application/json", "Authorization": "Bearer " + os.environ["OMLX_API_KEY"]})
    with urllib.request.urlopen(req, timeout=120) as resp:
        text = json.load(resp)["choices"][0]["message"].get("content") or ""
    # only leading list markers: a trailing number like "eGFR under 30" is part of the query
    return [re.sub(r"^\s*(?:[-*•]|\d+[.)、])\s*", "", line).strip().strip('"') for line in text.splitlines() if line.strip()][:3]


def search(query, kb):
    hits = cli("search", "chunks", query[:200], "--kb", kb, "--limit", "10", "--format", "json")["data"] or []
    return "\n".join(h.get("content") or "" for h in hits)


totals = {}
with open(OUT, "w") as f:
    for name, kb, run in SETS:
        for line in open(run + "/results.jsonl"):
            row = json.loads(line)
            if not row["facts"]:
                continue
            earlier = row.get("earlier") or []
            start = time.time()
            written = phrases(row["question"], earlier)
            model_seconds = round(time.time() - start, 1)
            glued = search((earlier[-1][:200] + " " if earlier else "") + row["question"], kb)
            per_phrase = [search(p, kb) for p in written]
            texts = {"glued": glued, "phrases": "\n".join(per_phrase), "both": "\n".join([search(row["question"], kb)] + per_phrase)}
            found = {k: [x for x in row["facts"] if has(x, t)] for k, t in texts.items()}
            for k in found:
                totals[(name, k)] = totals.get((name, k), 0) + (len(found[k]) == len(row["facts"]))
            totals[(name, "questions")] = totals.get((name, "questions"), 0) + 1
            f.write(json.dumps({"set": name, "id": row["id"], "question": row["question"], "earlier": earlier, "phrases": written,
                                "model_seconds": model_seconds, "facts": row["facts"], "found": found,
                                "chars": {k: len(t) for k, t in texts.items()}}, ensure_ascii=False) + "\n")
            marks = "  ".join(f"{k} {len(v)}/{len(row['facts'])}" for k, v in found.items())
            print(f"{name:7} {row['id']:12} {model_seconds:4}s  {marks}  {written}", flush=True)

for name, _, _ in SETS:
    n = totals[(name, "questions")]
    print(f"{name:7} every fact read: " + "  ".join(f"{k} {totals[(name, k)]}/{n}" for k in ("glued", "phrases", "both")))
