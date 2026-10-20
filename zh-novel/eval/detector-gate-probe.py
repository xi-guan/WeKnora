"""Item 20-2: ask the 35B about each span the 2B detector flagged; a flag is dropped only when the 35B says the
passages state it and the words it copies as evidence are verbatim in the passages or the question. Never prints the key.

usage (repo root, the key is in .env.local):
  uv run --env-file .env --env-file .env.local zh-novel/eval/detector-gate-probe.py [off|on] [--list|--report]
off / on: thinking off or on (default both, off first); a rerun skips spans already done for that arm
--list: the cases and the answer line each span sits in, no model calls; --report: the score of what is done
"""
import json
import os
import re
import statistics
import sys
import time
import urllib.request

EVAL = "/Users/xig/coaster/oss/WeKnora/zh-novel/eval/"
OUT = EVAL + "detector-gate-probe.jsonl"
MODEL = os.environ.get("GATE_MODEL", "Qwen3.6-35B-A3B-oQ4e-mtp")

SYSTEM = """You check one flagged part of an answer against the passages the answer was written from.

The flagged part is supported when a passage states it with the meaning the answer line gives it: the same fact in the same or other words, or a number computed directly from numbers a passage gives. Words taken from the user's question count as given. A name, number or phrase that appears in a passage but there belongs to someone else, another topic or another time does not support it. The answer calling something general knowledge or outside the knowledge base does not support it.

Reply with one JSON object only: {"supported": true or false, "evidence": "<the passage words that state it, copied exactly, at most 300 characters; empty when not supported>"}"""

USER = "Passages:\n{context}\n\nUser question:\n{question}\n\nAnswer line:\n{line}\n\nFlagged part:\n{span}"


def squash(text):
    return re.sub(r"\s+", " ", text).strip()


def answer_line(row, nth):
    """the lines holding the nth occurrence of the span (its order among equal spans of the answer), else the first"""
    answer, span = row["answer"], row["span"]
    starts = [m.start() for m in re.finditer(re.escape(span), answer)]
    if not starts:
        return ""
    i = starts[min(nth, len(starts) - 1)]
    return answer[answer.rfind("\n", 0, i) + 1:(answer.find("\n", i + len(span)) + 1 or len(answer) + 1) - 1].strip()


def cases():
    rows = [json.loads(line) for line in open(EVAL + "detector-flags.jsonl")]
    labels = json.load(open(EVAL + "detector-flags-labels.json"))
    seen = {}
    for r in rows:
        group = (r["src"], r["run"], r["id"], r["kind"], r["span"])
        r["line"] = answer_line(r, seen.get(group, 0))
        seen[group] = seen.get(group, 0) + 1
        r["label"], r["why"] = labels[r["key"]]
    return rows


def evidence_ok(evidence, case):
    # "…" may mark a cut; each piece must stand verbatim in the passages or the question
    text = squash(case["context"] + "\n" + case["question"])
    pieces = [squash(p) for p in re.split(r"…|\.\.\.", evidence or "")]
    pieces = [p for p in pieces if p]
    return bool(pieces) and all(p in text for p in pieces)


def ask(arm, case):
    body = {"model": MODEL, "temperature": 0, "max_tokens": 16384 if arm == "on" else 1024,
            "chat_template_kwargs": {"enable_thinking": arm == "on"},
            "messages": [{"role": "system", "content": SYSTEM},
                         {"role": "user", "content": USER.format(**case)}]}
    req = urllib.request.Request(os.environ["OMLX_BASE_URL"].rstrip("/") + "/chat/completions", json.dumps(body).encode(),
                                 {"Content-Type": "application/json", "Authorization": "Bearer " + os.environ["OMLX_API_KEY"]})
    start = time.time()
    with urllib.request.urlopen(req, timeout=600) as resp:
        out = json.load(resp)
    seconds = round(time.time() - start, 1)
    reply = out["choices"][0]["message"].get("content") or ""
    try:
        got = json.JSONDecoder().raw_decode(reply[reply.index("{"):])[0]
        supported, evidence = got["supported"] is True, str(got.get("evidence") or "")
    except (ValueError, KeyError, TypeError):
        supported, evidence = None, ""
    return supported, evidence, reply, seconds, (out.get("usage") or {}).get("prompt_tokens")


def report(done):
    for arm in ("off", "on"):
        recs = [r for r in done if r["arm"] == arm]
        if not recs:
            continue
        right = [r for r in recs if r["label"] == "right"]
        wrong = [r for r in recs if r["label"] == "wrong"]
        secs = sorted(r["seconds"] for r in recs)
        print(f"arm {arm}: {len(recs)} spans, right kept {sum(r['kept'] for r in right)}/{len(right)}, "
              f"wrong dropped {sum(not r['kept'] for r in wrong)}/{len(wrong)}, unparsed {sum(r['supported'] is None for r in recs)}, "
              f"said supported but evidence not verbatim {sum(bool(r['supported']) and not r['evidence_ok'] for r in recs)}, "
              f"seconds mean {statistics.mean(secs):.1f} p90 {secs[int(len(secs) * 0.9) - 1 if len(secs) > 1 else 0]} max {secs[-1]}")
        for r in right:
            if not r["kept"]:
                print(f"  ✗ right flag dropped {r['key']} {r['span'][:50]!r} evidence {r['evidence'][:120]!r}")
        for r in wrong:
            if r["kept"]:
                print(f"  · wrong flag kept {r['key']} {r['span'][:50]!r} supported={r['supported']} evidence {r['evidence'][:80]!r}")
        for r in recs:
            if r["label"] == "unclear":
                print(f"  ? unclear {r['key']} kept={r['kept']} evidence {r['evidence'][:80]!r}")


all_cases = cases()
if "--list" in sys.argv:
    for c in all_cases:
        print(f"{c['key']:48} {c['label']:7} ctx {len(c['context']):6} {c['span'][:40]!r} | {c['line'][:80]!r}")
    print(len(all_cases), "spans,", sum(not c["line"] for c in all_cases), "not found verbatim in the answer")
    sys.exit()

done = [json.loads(line) for line in open(OUT)] if os.path.exists(OUT) else []
if "--report" in sys.argv:
    report(done)
    sys.exit()

served = [m["id"] for m in json.load(urllib.request.urlopen(urllib.request.Request(
    os.environ["OMLX_BASE_URL"].rstrip("/") + "/models", headers={"Authorization": "Bearer " + os.environ["OMLX_API_KEY"]})))["data"]]
if MODEL not in served:
    sys.exit(f"{MODEL} not served by oMLX; served: {served} (set GATE_MODEL)")

arms = [a for a in ("off", "on") if a in sys.argv[1:]] or ["off", "on"]
smoke = {"context": "[Geography]\nFrance is a country in Europe. Its capital is Paris.", "question": "What is the capital of France and its population?",
         "line": "The capital of France is Paris, and it has 2 million inhabitants.", "span": "2 million inhabitants"}
with open(OUT, "a") as f:
    for arm in arms:
        supported, evidence, reply, seconds, _ = ask(arm, smoke)
        print(f"smoke {arm}: supported={supported} (want False) {seconds}s {reply[-200:]!r}", flush=True)
        have = {r["key"] for r in done if r["arm"] == arm}
        for c in all_cases:
            if c["key"] in have:
                continue
            supported, evidence, reply, seconds, tokens = ask(arm, c)
            ok = bool(supported) and evidence_ok(evidence, c)
            rec = {"arm": arm, "key": c["key"], "label": c["label"], "span": c["span"], "supported": supported,
                   "evidence": evidence, "evidence_ok": ok, "kept": not ok, "seconds": seconds, "prompt_tokens": tokens,
                   "reply": None if supported is not None else reply[-500:]}
            f.write(json.dumps(rec, ensure_ascii=False) + "\n")
            f.flush()
            done.append(rec)
            mark = "✓" if (c["label"] == "right") == rec["kept"] or c["label"] == "unclear" else "✗"
            print(f"{mark} {arm} {c['key']:48} {c['label']:7} kept={rec['kept']!s:5} {seconds:5}s {c['span'][:40]!r}", flush=True)
report(done)
