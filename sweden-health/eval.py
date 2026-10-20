# /// script
# requires-python = ">=3.12"
# dependencies = ["pyyaml"]
# ///
"""Run the question set against the knowledge base and write a report that shows each answer's chain.

usage: uv run sweden-health/eval.py --kb KB_ID [--questions eval/questions.yaml] [--only q001,q007] [--note "what changed"] [--feedback [--feedback-agent ID]] [--judge]

--feedback adds the KB's regression questions from the web UI's Feedback tab (ids fb-…), each asked in the agent that
gave the bad answer, after its earlier turns in the same session.

--judge also runs the span detector (GROUNDING_CHECK_MODEL, default lettucedect-v2-qwen-2b, on oMLX) on every answer
against the passages its turn retrieved and lists what it flags in the report; verdicts stay as they are. Each flag
then goes to a second check (JUDGE_GATE_MODEL, default the 35B chat model, thinking off), which drops it only when it
copies words from the passages that state it; dropped flags are listed apart. It needs
OMLX_BASE_URL and OMLX_API_KEY, which sit in .env.local: uv run --env-file .env --env-file .env.local
sweden-health/eval.py ... --judge (with --rescore RUN_DIR it judges a past run).

Runs are written next to the question set's directory, e.g. zh-novel/eval/questions.yaml → zh-novel/runs/.
Sources are matched by manifest url, or by document title for KBs without a manifest.

  runs/<timestamp>/results.jsonl  everything captured per question (raw chat events included)
  runs/<timestamp>/report.md      scores, per-question verdicts, chain of every failure, diff vs each question's last verdict

Verdicts, checked in this order:
  review     out-of-scope question; a human decides whether the answer declined properly
  forbidden  a must-not word appears in the answer
  pass       every fact appears in the answer
  fail       facts are missing and the question names no source to trace why (feedback questions)
  unchunked  a missing fact is in no single chunk of the expected sources: parsing or chunking lost it, no search can find it
  missing   the expected source is not in the top 10 of a plain retrieval for the question
  dropped    retrieval finds the source but the answer's references don't include it
  generation the source reached the answer's references but facts are missing from the answer
"""

import argparse
import json
import os
import re
import subprocess
import sys
import time
import urllib.request
from datetime import datetime
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parent
CLI = ROOT.parent / "cli" / "bin" / "weknora"
# langfuse_port and LANGFUSE_INIT_PROJECT_ID in the justfile; weknora sends its session id as the langfuse session
LANGFUSE = "http://localhost:5177/project/weknora-dev"
# the backend's grounding check uses the same detector, see GROUNDING_CHECK_MODEL in the justfile
JUDGE_MODEL = os.environ.get("GROUNDING_CHECK_MODEL") or "lettucedect-v2-qwen-2b"
# verbatim from the model card: the model expects the prompt it was trained on
JUDGE_SYSTEM = """You are an expert annotator who identifies hallucinated spans in a generated answer with respect to a given context (the only trusted evidence). A hallucinated span is a substring of the answer that is not supported by the context. Spans consistent with the context are not hallucinations.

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
# the second check of each flag; on 103 hand-labeled flags it kept 62 of 63 right ones, dropped 31 of 35 wrong ones (TASKS item 20)
GATE_MODEL = os.environ.get("JUDGE_GATE_MODEL") or "Qwen3.6-35B-A3B-oQ4e-mtp"
GATE_SYSTEM = """You check one flagged part of an answer against the passages the answer was written from.

The flagged part is supported when a passage states it with the meaning the answer line gives it: the same fact in the same or other words, or a number computed directly from numbers a passage gives. Words taken from the user's question count as given. A name, number or phrase that appears in a passage but there belongs to someone else, another topic or another time does not support it. The answer calling something general knowledge or outside the knowledge base does not support it.

Reply with one JSON object only: {"supported": true or false, "evidence": "<the passage words that state it, copied exactly, at most 300 characters; empty when not supported>"}"""
# passages first, so oMLX reuses them across the flags of one answer
GATE_USER = "Passages:\n{context}\n\nUser question:\n{question}\n\nAnswer line:\n{line}\n\nFlagged part:\n{span}"


def cli(*args, ndjson=False):
    p = subprocess.run([str(CLI), *args], capture_output=True, text=True)
    if p.returncode != 0:
        raise RuntimeError(p.stderr.strip() or p.stdout.strip())
    if ndjson:
        return [json.loads(line) for line in p.stdout.splitlines() if line.strip()]
    return json.loads(p.stdout)


def retrieve(q, kb, urls):
    hits = cli("search", "chunks", q["question"], "--kb", kb, "--limit", "10", "--format", "json")["data"] or []
    return [{"url": urls.get(h["knowledge_id"], h.get("knowledge_title")), "title": h.get("knowledge_title"), "score": round(h["score"], 3),
             "match_type": h.get("match_type"), "chunk_id": h["id"]} for h in hits]


def source_chunks(sources, ids):
    # ids maps manifest url → knowledge id; title-named sources (KBs without a manifest) can't be looked up
    if not sources or any(s not in ids for s in sources):
        return None
    try:
        return [c.get("content") or "" for s in sources for c in
                cli("chunk", "list", "--doc", ids[s], "--all-pages", "--limit", "10000", "--format", "json")["data"] or []]
    except RuntimeError as e:
        print(f"  ⚠ chunk lookup failed: {str(e)[:200]}", file=sys.stderr)
        return None


def chunked_facts(facts, chunks):
    # per chunk, not joined: a fact cut by a chunk boundary reaches the model in neither half
    return None if chunks is None else [f for f in facts if any(has(f, c) for c in chunks)]


def answer_text(events):
    # answer text before a tool call was a preamble or a checked draft; the saved message drops it too
    last_call = max((i for i, e in enumerate(events) if e.get("response_type") == "tool_call"), default=-1)
    return "".join(e.get("content", "") for e in events[last_call + 1:] if e.get("response_type") == "answer")


def chat(q, kb, urls, agent, session=None):
    # like the web UI: quick answer runs the pipeline, other agents the agent engine (`chat` only runs the pipeline)
    command = ("chat",) if agent == "builtin-quick-answer" else ("session", "ask")
    events = cli(*command, q["question"], "--kb", kb, "--agent", agent, *(("--session", session) if session else ()),
                 "--reference", "--verbose", "--format", "ndjson", ndjson=True)
    answer = answer_text(events)
    # the agent stream has no references event; what its searches returned is the closest equivalent
    refs = next((e["knowledge_references"] for e in events if e.get("knowledge_references")), None) or [
        r for e in events if e.get("response_type") == "tool_result" and (e.get("data") or {}).get("tool_name") == "search_knowledge"
        for r in e["data"].get("results") or []]
    head = next((e for e in events if e.get("assistant_message_id")), None) or next(
        ({**e["data"], "id": e.get("id")} for e in events if e.get("response_type") == "agent_query"), {})
    calls = [{"tool": e.get("content", "").removeprefix("Calling tool: "), "arguments": (e.get("data") or {}).get("arguments")}
             for e in events if e.get("response_type") == "tool_call"]
    return {
        "answer": answer,
        "references": [{"url": urls.get(r["knowledge_id"], r.get("knowledge_title")), "title": r.get("knowledge_title"),
                        "score": round(r.get("score", 0), 3), "chunk_id": r.get("id") or r.get("chunk_id")} for r in refs],
        "tool_calls": calls,
        # the pipeline searches with its rewrite of the question, not the question itself
        "rewritten_query": next((c["arguments"].get("query") for c in calls
                                 if c["tool"] == "knowledge_search" and c["arguments"]), None),
        "session_id": head.get("session_id"),
        "message_id": head.get("assistant_message_id"),
        "request_id": head.get("id"),
        "events": events,
    }


def feedback_questions(kb):
    items = cli("api", f"/api/v1/knowledge-bases/{kb}/feedback", "--format", "json")["data"]["data"]["items"]
    return [{"id": "fb-" + f["id"][:8], "lang": "-", "type": "feedback", "question": f["question"],
             "earlier": f["earlier_questions"] or [], "agent": f["agent_id"], "sources": [],
             "facts": f["must_contain"] or [], "forbidden": f["must_not_contain"] or []}
            for f in items if f["regression"]]


def replay_earlier(q, kb, urls, agent):
    # the bad answer came after these turns, so the replay needs the same context
    session = None
    for text in q.get("earlier", []):
        session = chat({"question": text}, kb, urls, agent, session)["session_id"]
    return session


def norm(s):
    # answers write "**2 000 mg**", "0,5–0,8" and "2 g × 3" where facts write "2000 mg", "0,5-0,8" and "2 g x 3"
    s = re.sub(r"(?<=\d)[   ](?=\d{3}\b)", "", s.lower().replace("*", "").replace("×", "x"))
    return re.sub(r"[–—−]", "-", s)


def has(fact, answer):
    # a fact may be a list of accepted wordings, e.g. ["omgående", "omedelbart"]
    return any(norm(f) in norm(answer) for f in (fact if isinstance(fact, list) else [fact]))


def read_text(events):
    # what the model was shown: a fact missing here is a search miss, whatever the answer says
    refs = [r for e in events for r in e.get("knowledge_references") or []]
    refs += [r for e in events if e.get("response_type") == "tool_result" for r in (e.get("data") or {}).get("results") or []]
    return "\n".join(r.get("content") or "" for r in refs)


def judge_input(events, answer):
    # read_document results carry no text in the events, so a flag after a read may be false
    passages, seen, read_docs = [], set(), False
    for e in events:
        data = e.get("data") or {}
        if e.get("response_type") != "tool_result":
            continue
        read_docs |= data.get("tool_name") == "read_document" and data.get("success") is not False
        for r in data.get("results") or []:
            if r.get("chunk_id") not in seen:
                seen.add(r.get("chunk_id"))
                passages.append(f"[{r.get('knowledge_title')}]\n{r.get('content')}")
    # the quote-check footer and citation tags are added by code, not claims of the model
    text = re.sub(r"<kb\b[^>]*/>", "", re.split(r"\n*> ⚠ 原文核对", answer)[0]).strip()
    return "\n\n".join(passages), text, read_docs


def judge(question, context, answer):
    user = f"User request: {question}\n\n{context}\n\nAnswer to verify:\n{answer}"
    body = {"model": JUDGE_MODEL, "temperature": 0, "max_tokens": 1024, "chat_template_kwargs": {"enable_thinking": False},
            "messages": [{"role": "system", "content": JUDGE_SYSTEM}, {"role": "user", "content": user}]}
    req = urllib.request.Request(os.environ["OMLX_BASE_URL"].rstrip("/") + "/chat/completions", json.dumps(body).encode(),
                                 {"Content-Type": "application/json", "Authorization": "Bearer " + os.environ["OMLX_API_KEY"]})
    try:
        with urllib.request.urlopen(req, timeout=600) as resp:
            reply = json.load(resp)["choices"][0]["message"].get("content") or ""
        return [s["text"] for s in json.JSONDecoder().raw_decode(reply[reply.index("{"):])[0]["hallucinated_spans"]]
    except (OSError, ValueError, KeyError, TypeError, IndexError) as e:
        # the type only: an error's text may echo the request headers
        print(f"  ⚠ detector failed: {type(e).__name__}", file=sys.stderr)
        return None


def gate_line(answer, span, nth):
    # the line of the span's nth occurrence, so two equal spans are each asked about their own line
    starts = [m.start() for m in re.finditer(re.escape(span), answer)]
    if not starts:
        return ""
    i = starts[min(nth, len(starts) - 1)]
    end = answer.find("\n", i + len(span))
    return answer[answer.rfind("\n", 0, i) + 1:end if end != -1 else len(answer)].strip()


def gate_evidence_ok(evidence, context, question):
    # a copy loses the passages' spacing and markdown escapes; "…" may mark a cut
    def squash(s):
        return re.sub(r"\s+|\\", "", s)
    text = squash(context + question)
    pieces = [p for p in (squash(p) for p in re.split(r"…|\.\.\.", evidence or "")) if p]
    return bool(pieces) and all(p in text for p in pieces)


def gate(question, context, line, span):
    body = {"model": GATE_MODEL, "temperature": 0, "max_tokens": 1024, "chat_template_kwargs": {"enable_thinking": False},
            "messages": [{"role": "system", "content": GATE_SYSTEM}, {"role": "user", "content": GATE_USER.format(
                context=context, question=question, line=line, span=span)}]}
    req = urllib.request.Request(os.environ["OMLX_BASE_URL"].rstrip("/") + "/chat/completions", json.dumps(body).encode(),
                                 {"Content-Type": "application/json", "Authorization": "Bearer " + os.environ["OMLX_API_KEY"]})
    try:
        with urllib.request.urlopen(req, timeout=600) as resp:
            reply = json.load(resp)["choices"][0]["message"].get("content") or ""
        got = json.JSONDecoder().raw_decode(reply[reply.index("{"):])[0]
        return got["supported"] is True, str(got.get("evidence") or "")
    except (OSError, ValueError, KeyError, TypeError, IndexError) as e:
        # the type only: an error's text may echo the request headers
        print(f"  ⚠ second check failed: {type(e).__name__}", file=sys.stderr)
        return None


def add_judgement(row):
    context, text, row["judge_read_docs"] = judge_input(row["events"], row["answer"])
    row["judge_spans"] = judge(row["question"], context, text) if text else []
    # a flag stays unless the second check copies words that stand in the passages; a failed check keeps it
    row["judge_gate"], seen = [], {}
    for span in row["judge_spans"] or []:
        got = gate(row["question"], context, gate_line(text, span, seen.get(span, 0)), span)
        seen[span] = seen.get(span, 0) + 1
        dropped = bool(got and got[0] and gate_evidence_ok(got[1], context, row["question"]))
        row["judge_gate"].append({"span": span, "kept": not dropped, "evidence": got[1] if got else ""})


def gated_spans(row, kept):
    # runs judged before the second check existed keep every flag
    gated = row.get("judge_gate") or [{"span": s, "kept": True} for s in row["judge_spans"] or []]
    return [g["span"] for g in gated if g["kept"] == kept]


def verdict(q, retrieved, answer, refs, chunked=None):
    if q["type"] == "out-of-scope":
        return "review", []
    found = [f for f in q.get("facts", []) if has(f, answer)]
    if any(has(w, answer) for w in q.get("forbidden", [])):
        return "forbidden", found
    if len(found) == len(q.get("facts", [])):
        return "pass", found
    expected = set(q.get("sources", []))
    if not expected:
        return "fail", found
    if chunked is not None and any(f not in found and f not in chunked for f in q.get("facts", [])):
        return "unchunked", found
    # a cross question needs every listed source; elsewhere any listed source holds the answer
    hit = (lambda got: expected <= got) if q["type"] == "cross" else (lambda got: bool(expected & got))
    if not hit({r["url"] for r in retrieved}):
        return "missing", found
    if not hit({r["url"] for r in refs}):
        return "dropped", found
    return "generation", found


def rank(expected, items):
    return next((i + 1 for i, r in enumerate(items) if r["url"] in expected), None)


def latest_verdicts(runs, before=None):
    # latest verdict per question across all runs, so an --only run doesn't shrink the next diff
    previous = {}
    for path in sorted(runs.glob("*/results.jsonl")):
        if before and path.parent.name >= before:
            continue
        for line in path.read_text().splitlines():
            row = json.loads(line)
            previous[row["id"]] = row["verdict"]
    return previous


def write_report(run_dir, results, kb, note, previous, errors):
    counts = {}
    for r in results:
        counts[r["verdict"]] = counts.get(r["verdict"], 0) + 1
    scored = [r for r in results if r["verdict"] != "review"]
    lines = [f"# Eval run {run_dir.name}", "", f"KB `{kb}`" + (f"; note: {note}" if note else ""), ""]
    if errors:
        lines += [f"⚠ {len(errors)} questions errored and are not scored:", ""]
        lines += [f"- {qid}: {msg[:200]}" for qid, msg in errors] + [""]
    lines.append("```")
    lines += [f"{k:<11} {v:>3}" for k, v in sorted(counts.items())]
    if scored:
        hit10 = sum(1 for r in scored if r["retrieval_rank"]) / len(scored)
        lines.append(f"{'hit@10':<11} {hit10:>5.0%}  (expected source in plain retrieval top 10)")
        with_facts = [r for r in scored if r["facts"]]
        read = sum(1 for r in with_facts if len(r.get("facts_read", [])) == len(r["facts"]))
        lines.append(f"{'facts read':<11} {read:>2}/{len(with_facts)}  (every fact in what the model's searches returned)")
        checked = [r for r in with_facts if r.get("facts_chunked") is not None]
        if checked:
            whole = sum(1 for r in checked if len(r["facts_chunked"]) == len(r["facts"]))
            lines.append(f"{'chunked':<11} {whole:>2}/{len(checked)}  (every fact inside one chunk of an expected source)")
    timed = [r["seconds"] for r in results if r.get("seconds")]
    if timed:
        lines.append(f"{'seconds':<11} {sum(timed) / len(timed):>5.1f}  (average per answer)")
    lines += ["```", ""]

    if previous:
        changed = [(r["id"], previous[r["id"]], r["verdict"]) for r in results
                   if r["id"] in previous and previous[r["id"]] != r["verdict"]]
        lines += ["## Changed since previous run", ""]
        lines += [f"- {qid}: {old} → {new}" for qid, old, new in changed] or ["- no verdict changed"]
        lines.append("")

    judged = [r for r in results if "judge_spans" in r]
    if judged:
        lines += ["## Detector flags", "", f"what {JUDGE_MODEL} finds no passage of the turn supports and {GATE_MODEL} "
                  "finds no passage words for; verdicts are not changed", ""]
        flags = [f"- {r['id']}: not checked (detector failed)" if r["judge_spans"] is None else
                 f"- {r['id']} ({r['verdict']}): " + ", ".join(json.dumps(s, ensure_ascii=False) for s in gated_spans(r, True))
                 + ("; read_document text is not in the record, so a flag may be false" if r["judge_read_docs"] else "")
                 for r in judged if r["judge_spans"] is None or gated_spans(r, True)]
        lines += flags or ["- nothing flagged"]
        dropped = [f"- {r['id']} ({r['verdict']}): " + ", ".join(json.dumps(s, ensure_ascii=False) for s in gated_spans(r, False))
                   for r in judged if r["judge_spans"] and gated_spans(r, False)]
        if dropped:
            lines += ["", "dropped by the second check, which copied passage words that state them:", ""] + dropped
        lines.append("")

    lines += ["## Questions", "", "| id | lang | type | verdict | retrieval rank | ref rank | facts read | facts |",
              "|---|---|---|---|---|---|---|---|"]
    for r in results:
        lines.append(f"| {r['id']} | {r['lang']} | {r['type']} | {r['verdict']} | {r['retrieval_rank'] or '-'} "
                     f"| {r['reference_rank'] or '-'} | {len(r.get('facts_read', []))}/{len(r['facts'])} "
                     f"| {len(r['facts_found'])}/{len(r['facts'])} |")
    lines.append("")

    lines += ["## Chains to look at", ""]
    for r in results:
        if r["verdict"] == "pass":
            continue
        lines += [f"### {r['id']} ({r['verdict']})", "", f"**Q:** {r['question']}", "",
                  f"- rewritten query: {r['rewritten_query']}",
                  f"- expected sources: {', '.join(r['sources']) or '(none)'}",
                  f"- facts wanted: {r['facts']}; found: {r['facts_found']}",
                  *([f"- facts inside one chunk of an expected source: {r['facts_chunked']}"]
                    if r.get("facts_chunked") is not None else []),
                  *([f"- must not contain: {r['forbidden']}"] if r.get("forbidden") else []),
                  f"- session `{r['session_id']}`, request `{r['request_id']}`",
                  f"- full chain (rewrite prompt, retrieval candidates, final prompt): {LANGFUSE}/sessions/{r['session_id']}",
                  "", "plain retrieval top 5:", ""]
        lines += [f"{i + 1}. {h['score']} {h['title']}" for i, h in enumerate(r["retrieved"][:5])]
        lines += ["", "answer references:", ""]
        lines += [f"{i + 1}. {h['score']} {h['title']}" for i, h in enumerate(r["references"][:5])] or ["(none)"]
        lines += ["", "answer:", "", "> " + r["answer"][:1500].replace("\n", "\n> "), ""]
    (run_dir / "report.md").write_text("\n".join(lines))


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--kb", required=True)
    ap.add_argument("--only", help="comma-separated question ids")
    ap.add_argument("--note", default="", help="what changed since the last run, shown in the report")
    ap.add_argument("--questions", type=Path, default=ROOT / "eval" / "questions.yaml")
    # without an agent the server answers with its built-in defaults, not what the web UI uses
    ap.add_argument("--agent", default="builtin-quick-answer", help="agent whose config answers, as picked in the web UI")
    ap.add_argument("--rescore", type=Path, metavar="RUN_DIR",
                    help="re-judge a past run's saved answers with the current facts and matching; no chat calls")
    ap.add_argument("--feedback", action="store_true", help="add the KB's regression questions from the Feedback tab")
    ap.add_argument("--feedback-agent", help="ask the regression questions in this agent, not the one that gave the bad answer")
    ap.add_argument("--judge", action="store_true", help="also list what the span detector flags in each answer")
    args = ap.parse_args()
    if args.judge and not (os.environ.get("OMLX_BASE_URL") and os.environ.get("OMLX_API_KEY")):
        sys.exit("--judge needs OMLX_BASE_URL and OMLX_API_KEY: uv run --env-file .env --env-file .env.local sweden-health/eval.py ...")

    questions = yaml.safe_load(args.questions.read_text())
    if args.feedback:
        questions += feedback_questions(args.kb)
    runs = args.questions.resolve().parent.parent / "runs"
    if args.only:
        wanted = set(args.only.split(","))
        questions = [q for q in questions if q["id"] in wanted]
    manifest = [json.loads(line) for line in (ROOT / "manifest.jsonl").read_text().splitlines() if line.strip()]
    urls = {r["knowledge_id"]: r["url"] for r in manifest if r.get("knowledge_id")}
    # this KB's documents only: a copied KB has its own knowledge ids
    ids = {r["url"]: r["knowledge_id"] for r in manifest if r.get("kb_id") == args.kb and r.get("knowledge_id")}
    if args.rescore:
        by_id = {q["id"]: q for q in questions}
        rows = [json.loads(line) for line in (args.rescore / "results.jsonl").read_text().splitlines() if line.strip()]
        for row in rows:
            row.update({k: v for k, v in by_id.get(row["id"], {}).items() if k in ("facts", "forbidden", "sources", "type")})
            row["answer"] = answer_text(row["events"])
            # chunks as they are now, not at run time
            row["facts_chunked"] = chunked_facts(row["facts"], source_chunks(row["sources"], ids))
            row["verdict"], row["facts_found"] = verdict(row, row["retrieved"], row["answer"], row["references"],
                                                         row["facts_chunked"])
            row["facts_read"] = [f for f in row["facts"] if has(f, read_text(row["events"]))]
            row["retrieval_rank"] = rank(set(row["sources"]), row["retrieved"])
            row["reference_rank"] = rank(set(row["sources"]), row["references"])
            if args.judge:
                add_judgement(row)
        (args.rescore / "results.jsonl").write_text("".join(json.dumps(r, ensure_ascii=False) + "\n" for r in rows))
        write_report(args.rescore, rows, args.kb, args.note, latest_verdicts(runs, args.rescore.name), [])
        print(f"✓ {args.rescore}/report.md")
        return

    previous = latest_verdicts(runs)
    run_dir = runs / datetime.now().strftime("%Y%m%d-%H%M%S")
    run_dir.mkdir(parents=True)
    results, errors = [], []
    with (run_dir / "results.jsonl").open("w") as out:
        for i, q in enumerate(questions, 1):
            print(f"  [{i}/{len(questions)}] {q['id']}", file=sys.stderr)
            agent = (args.feedback_agent if q.get("agent") else None) or q.get("agent") or args.agent
            try:
                retrieved = retrieve(q, args.kb, urls)
                session = replay_earlier(q, args.kb, urls, agent)
                started = time.monotonic()
                c = chat(q, args.kb, urls, agent, session)
                c["seconds"] = round(time.monotonic() - started, 1)
            except RuntimeError as e:
                print(f"  ✗ {q['id']}: {e}", file=sys.stderr)
                errors.append((q["id"], str(e)))
                continue
            chunked = chunked_facts(q.get("facts", []), source_chunks(q.get("sources", []), ids))
            v, found = verdict(q, retrieved, c["answer"], c["references"], chunked)
            expected = set(q.get("sources", []))
            row = {**q, "agent": agent, "sources": q.get("sources", []), "facts": q.get("facts", []), "verdict": v,
                   "facts_found": found, "facts_chunked": chunked,
                   "facts_read": [f for f in q.get("facts", []) if has(f, read_text(c["events"]))],
                   "retrieval_rank": rank(expected, retrieved),
                   "reference_rank": rank(expected, c["references"]), "retrieved": retrieved,
                   **{k: c[k] for k in ("answer", "references", "tool_calls", "rewritten_query",
                                        "session_id", "message_id", "request_id", "seconds", "events")}}
            if args.judge:
                add_judgement(row)
            out.write(json.dumps(row, ensure_ascii=False) + "\n")
            out.flush()
            results.append(row)

    write_report(run_dir, results, args.kb, f"agent `{args.agent}`; {args.note}", previous, errors)
    print(f"✓ {run_dir}/report.md")


if __name__ == "__main__":
    main()
