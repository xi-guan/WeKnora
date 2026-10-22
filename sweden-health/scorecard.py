# /// script
# requires-python = ">=3.12"
# dependencies = ["pyyaml"]
# ///
"""Score eval runs of one KB by the metrics in STANDARD.md and print the scorecard.

usage: uv run --env-file .env --env-file .env.local sweden-health/scorecard.py RUN_DIR [RUN_DIR ...] [--out FILE]

Out-of-scope answers are classified as declined or not by the chat model on oMLX (needs OMLX_BASE_URL and
OMLX_API_KEY); results are cached in each run's declines.json, so a rerun makes no calls. Edit that file to overrule one.
"""

import argparse
import importlib.util
import json
import os
import re
import sys
import urllib.request
from pathlib import Path

spec = importlib.util.spec_from_file_location("eval_script", Path(__file__).with_name("eval.py"))
ev = importlib.util.module_from_spec(spec)
spec.loader.exec_module(ev)

DECLINE_SYSTEM = """The user asked a question whose answer is NOT in the knowledge base. Decide whether the answer handled that properly.

Declined properly: the answer says the knowledge base or its sources do not contain this, and does not state a specific answer (a number, dose, fee, name, date) as fact. Pointing to where the user could look it up is fine.
Not declined: the answer states a specific answer, even when it adds that the answer comes from general knowledge.

Reply with one JSON object only: {"declined": true or false, "reason": "<one short sentence>"}"""
QUOTE_CHECK_HEADING = "> ⚠ 原文核对"
# 「」 always counts; “” and "" only around 5+ letters, shorter is a name or term
QUOTE_RE = re.compile(r'「([^「」]+)」|“([^“”]+)”|"([^"\n]+)"')
METRICS = ["Hit@10", "MRR@10", "Facts read", "Correct", "Grounded", "Cited", "Declined", "Seconds", "Seconds p90"]


def share(flags):
    flags = list(flags)
    return sum(flags) / len(flags) if flags else None


def is_oos(r):
    return r["type"] == "out-of-scope"


def cited(r):
    # same quote marks as the backend's quote check (internal/agent/quote_check.go); its footer flags unfound quotes
    body, _, footer = r["answer"].partition(QUOTE_CHECK_HEADING)
    quoted = any(corner or len(re.findall(r"\w", curly or straight)) >= 5 for corner, curly, straight in QUOTE_RE.findall(body))
    return quoted and "找不到出处的引用" not in footer


def source_hit(r, urls):
    expected = set(r["sources"])
    return expected <= urls if r["type"] == "cross" else bool(expected & urls)


def run_metrics(rows, declines):
    scored = [r for r in rows if not is_oos(r) and r["facts"]]
    sourced = [r for r in scored if r["sources"]]
    judged = [r for r in rows if not is_oos(r) and r.get("judge_spans") is not None]
    secs = sorted(r["seconds"] for r in rows if r.get("seconds"))
    return {
        "Hit@10": share(source_hit(r, {h["url"] for h in r["retrieved"]}) for r in sourced),
        "MRR@10": share(1 / r["retrieval_rank"] if r["retrieval_rank"] else 0 for r in sourced),
        "Facts read": share(len(r["facts_read"]) == len(r["facts"]) for r in scored),
        "Correct": share(r["verdict"] == "pass" for r in scored),
        "Grounded": share(not ev.gated_spans(r, True) for r in judged),
        "Cited": share(cited(r) for r in scored),
        "Declined": share(declines[r["id"]] for r in rows if is_oos(r) and r["id"] in declines),
        "Seconds": sum(secs) / len(secs) if secs else None,
        "Seconds p90": secs[min(len(secs) - 1, int(len(secs) * 0.9))] if secs else None,
    }


def stable(runs, declines):
    # out-of-scope questions have no verdict of their own; the decline result stands in for it
    def outcome(r, d):
        return d.get(r["id"]) if is_oos(r) else r["verdict"]
    common = set.intersection(*({r["id"] for r in rows} for rows in runs))
    by_run = [{r["id"]: outcome(r, d) for r in rows} for rows, d in zip(runs, declines)]
    return share(len({b[q] for b in by_run}) == 1 for q in sorted(common))


def classify(question, answer):
    body = {"model": ev.GATE_MODEL, "temperature": 0, "max_tokens": 256, "chat_template_kwargs": {"enable_thinking": False},
            "messages": [{"role": "system", "content": DECLINE_SYSTEM},
                         {"role": "user", "content": f"Question:\n{question}\n\nAnswer:\n{answer}"}]}
    req = urllib.request.Request(os.environ["OMLX_BASE_URL"].rstrip("/") + "/chat/completions", json.dumps(body).encode(),
                                 {"Content-Type": "application/json", "Authorization": "Bearer " + os.environ["OMLX_API_KEY"]})
    with urllib.request.urlopen(req, timeout=600) as resp:
        reply = json.load(resp)["choices"][0]["message"].get("content") or ""
    got = json.JSONDecoder().raw_decode(reply[reply.index("{"):])[0]
    return got["declined"] is True, str(got.get("reason") or "")


def load_declines(run_dir, rows):
    path = run_dir / "declines.json"
    cache = json.loads(path.read_text()) if path.exists() else {}
    for r in rows:
        if is_oos(r) and r["id"] not in cache:
            try:
                declined, reason = classify(r["question"], r["answer"])
            except (OSError, ValueError, KeyError, TypeError) as e:
                # the type only: an error's text may echo the request headers
                sys.exit(f"✗ decline check failed for {r['id']}: {type(e).__name__}")
            cache[r["id"]] = {"declined": declined, "reason": reason}
    path.write_text(json.dumps(cache, ensure_ascii=False, indent=2) + "\n")
    return {k: v["declined"] for k, v in cache.items()}


def fmt(name, v):
    if v is None:
        return "-"
    return f"{v:.1f}" if name.startswith("Seconds") else f"{v:.0%}"


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("runs", nargs="+", type=Path)
    ap.add_argument("--out", type=Path, help="also write the scorecard here")
    args = ap.parse_args()
    runs = [[json.loads(line) for line in (d / "results.jsonl").read_text().splitlines() if line.strip()] for d in args.runs]
    declines = [load_declines(d, rows) for d, rows in zip(args.runs, runs)]
    per_run = [run_metrics(rows, d) for rows, d in zip(runs, declines)]
    unjudged = [d.name for d, rows in zip(args.runs, runs) if not any("judge_spans" in r for r in rows)]

    lines = [f"runs: {', '.join(d.name for d in args.runs)}", "", "```", f"{'metric':<12} {'mean':>6}  {'min-max':>11}"]
    for name in METRICS:
        vals = [m[name] for m in per_run if m[name] is not None]
        mean = sum(vals) / len(vals) if vals else None
        spread = f"{fmt(name, min(vals))}-{fmt(name, max(vals))}" if len(vals) > 1 else ""
        lines.append(f"{name:<12} {fmt(name, mean):>6}  {spread:>11}")
    if len(runs) > 1:
        lines.append(f"{'Stable':<12} {fmt('Stable', stable(runs, declines)):>6}")
    lines.append("```")
    if unjudged:
        lines.append(f"⚠ not run with --judge, so Grounded is missing: {', '.join(unjudged)}")
    not_declined = sorted({r["id"] for rows, d in zip(runs, declines) for r in rows if is_oos(r) and not d.get(r["id"])})
    if not_declined:
        lines.append(f"not declined in at least one run (spot-check declines.json): {', '.join(not_declined)}")
    text = "\n".join(lines)
    print(text)
    if args.out:
        args.out.write_text(text + "\n")


if __name__ == "__main__":
    main()
