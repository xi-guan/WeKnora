"""Part 6 step 2a: ask omlx which names in a saved answer the retrieved passages do not state. Never prints the key.

usage (from the repo root, the key comes from .env): uv run --env-file .env zh-novel/eval/claim-check-probe.py
"""
import json
import os
import re
import time
import urllib.request

URL = "http://localhost:8200/v1/chat/completions"
MODEL = "Qwen3.6-35B-A3B-oQ4e-mtp"
RUNS = "/Users/xig/coaster/oss/WeKnora/zh-novel/runs/"
OUT = "/tmp/claim-check-probe-v2.jsonl"
CASES = [("20261006-143940", "fb-a9942e43"), ("20261006-140441", "fb-a9942e43"),
         ("20261006-140441", "fb-ce9da709"), ("20261006-143940", "fb-ce9da709")]
CASES += [("20261006-143940", q) for q in
          ["z001", "z002", "z003", "z004", "z005", "z006", "z007", "z009", "z010", "z011", "z012", "fb-bc1fdd56"]]

PROMPT = """You check an answer against the source passages it was written from.

Step 1: take each name, title or number the answer gives as part of its answer to the question.
Step 2: for each one, look for a passage sentence that states it in the role the answer gives it. Example: the answer names X as the 13th sword; a sentence where X is merely near "13 swords", or is someone else's sword, does not count.
Step 3: report only the items with no such sentence. Most answers have none. Ignore wording, style, and statements that something was not found.
Reply with one line per unsupported item: <item> | <what the answer claims> | <closest passage words>. If every item is supported, reply exactly: NONE

Question:
{question}

Answer:
{answer}

Passages:
{passages}"""


def load(run, qid):
    for line in open(RUNS + run + "/results.jsonl"):
        r = json.loads(line)
        if r["id"] == qid:
            return r


def passages(row):
    out = []
    for e in row["events"]:
        if e.get("response_type") == "tool_result":
            out += [res["content"] for res in (e.get("data") or {}).get("results") or []]
    return "\n\n---\n\n".join(out)


with open(OUT, "w") as f:
    for run, qid in CASES:
        row = load(run, qid)
        answer = re.split(r"\n+> ⚠ 原文核对", row["answer"])[0]
        # without enable_thinking the model answered in 1-4 s and listed every item, supported or not
        body = {"model": MODEL, "temperature": 0, "max_tokens": 16384, "chat_template_kwargs": {"enable_thinking": True},
                "messages": [{"role": "user", "content": PROMPT.format(
            question=row["question"], answer=answer, passages=passages(row))}]}
        req = urllib.request.Request(URL, json.dumps(body).encode(), {
            "Content-Type": "application/json", "Authorization": "Bearer " + os.environ["OMLX_API_KEY"]})
        start = time.time()
        with urllib.request.urlopen(req, timeout=600) as resp:
            out = json.load(resp)
        msg = out["choices"][0]["message"]
        verdict = (msg.get("content") or "").strip()
        reasoning = msg.get("reasoning_content") or msg.get("reasoning") or ""
        seconds = round(time.time() - start, 1)
        f.write(json.dumps({"run": run, "id": qid, "seconds": seconds, "verdict": verdict, "reasoning": reasoning},
                           ensure_ascii=False) + "\n")
        print(f"{run} {qid:12} {seconds:5}s  {verdict[:300]!r}", flush=True)
