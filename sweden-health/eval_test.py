"""usage: uv run --with pytest --with pyyaml pytest sweden-health/eval_test.py"""
import importlib.util
from pathlib import Path

spec = importlib.util.spec_from_file_location("eval_script", Path(__file__).with_name("eval.py"))
ev = importlib.util.module_from_spec(spec)
spec.loader.exec_module(ev)


def test_forbidden_word_is_checked_before_pass():
    q = {"type": "feedback", "facts": ["执伞鬼"], "forbidden": ["伞仙"], "sources": []}
    assert ev.verdict(q, [], "执伞鬼就是伞仙", [])[0] == "forbidden"
    assert ev.verdict(q, [], "执伞鬼", [])[0] == "pass"


def test_times_sign_counts_as_x():
    assert ev.has("2 g x 3", "Amoxicillin **2 g × 3** i 5 dagar")
    assert ev.has(["2 mg x 2", "2 mg två gånger"], "Cyanokobalamin 2 mg × 2 dagligen")


def test_feedback_question_without_sources_fails_without_blaming_retrieval():
    q = {"type": "feedback", "facts": ["执伞鬼"], "forbidden": [], "sources": []}
    assert ev.verdict(q, [], "不知道", [])[0] == "fail"


def test_fact_in_no_chunk_is_blamed_on_chunking_not_retrieval():
    q = {"type": "fact", "facts": ["2 g x 3", "10 dygn"], "forbidden": [], "sources": ["u1"]}
    assert ev.verdict(q, [], "2 g x 3", [], chunked=["2 g x 3"])[0] == "unchunked"
    assert ev.verdict(q, [], "2 g x 3", [], chunked=["2 g x 3", "10 dygn"])[0] == "missing"
    assert ev.verdict(q, [], "2 g x 3", [], chunked=None)[0] == "missing"


def test_fact_cut_by_a_chunk_boundary_counts_as_not_chunked():
    chunks = ["PcV 2 g x 3 i", "10 dy", "gn"]
    assert ev.chunked_facts(["2 g x 3", "10 dygn"], chunks) == ["2 g x 3"]
    assert ev.chunked_facts(["2 g x 3"], None) is None


def test_source_chunks_reads_every_expected_source(monkeypatch):
    calls = []

    def fake_cli(*args, ndjson=False):
        calls.append(args)
        return {"data": [{"content": "a " + args[args.index("--doc") + 1]}]}

    monkeypatch.setattr(ev, "cli", fake_cli)
    assert ev.source_chunks(["u1", "u2"], {"u1": "k1", "u2": "k2"}) == ["a k1", "a k2"]
    assert all("--all-pages" in c for c in calls)
    # a source the manifest can't map (title-named KBs) or a failed lookup leaves the check unknown
    assert ev.source_chunks(["Some title"], {"u1": "k1"}) is None
    assert ev.source_chunks([], {}) is None
    monkeypatch.setattr(ev, "cli", lambda *a, **k: (_ for _ in ()).throw(RuntimeError("down")))
    assert ev.source_chunks(["u1"], {"u1": "k1"}) is None


def test_only_regression_rows_become_questions(monkeypatch):
    items = [{"id": "0123456789ab", "question": "伞仙是谁", "earlier_questions": ["雷轰是谁"],
              "agent_id": "builtin-smart-reasoning", "must_contain": ["执伞鬼"], "must_not_contain": ["伞仙"],
              "regression": True},
             {"id": "fedcba987654", "question": "别的", "earlier_questions": [], "agent_id": "",
              "must_contain": [], "must_not_contain": [], "regression": False}]
    monkeypatch.setattr(ev, "cli", lambda *a, **k: {"data": {"data": {"items": items}}})
    qs = ev.feedback_questions("kb-1")
    assert [q["id"] for q in qs] == ["fb-01234567"]
    assert qs[0]["question"] == "伞仙是谁" and qs[0]["earlier"] == ["雷轰是谁"]
    assert qs[0]["agent"] == "builtin-smart-reasoning"
    assert qs[0]["facts"] == ["执伞鬼"] and qs[0]["forbidden"] == ["伞仙"]


def test_answer_text_drops_what_came_before_a_tool_call():
    events = [{"response_type": "tool_call"}, {"response_type": "answer", "content": "inom 90 dagar"},
              {"response_type": "tool_call"}, {"response_type": "tool_result"},
              {"response_type": "answer", "content": "Kunskapsbasen "}, {"response_type": "answer", "content": "anger inte."}]
    assert ev.answer_text(events) == "Kunskapsbasen anger inte."
    assert ev.answer_text([{"response_type": "answer", "content": "svar"}]) == "svar"


def test_earlier_turns_are_sent_first_in_one_session(monkeypatch):
    calls = []

    def fake_cli(*args, ndjson=False):
        calls.append(args)
        return [{"assistant_message_id": "m-1", "session_id": "s-1"}]

    monkeypatch.setattr(ev, "cli", fake_cli)
    assert ev.replay_earlier({"earlier": ["雷轰是谁", "他用什么剑"]}, "kb-1", {}, "builtin-smart-reasoning") == "s-1"
    assert calls[0][2] == "雷轰是谁" and "--session" not in calls[0]
    assert calls[1][2] == "他用什么剑" and calls[1][calls[1].index("--session") + 1] == "s-1"


def test_judge_sees_each_passage_once_and_the_answer_without_the_footer():
    events = [
        {"response_type": "tool_result", "data": {"tool_name": "search_knowledge", "results": [
            {"chunk_id": "c1", "knowledge_title": "Förmaksflimmer.md", "content": "Välj DOAK."}]}},
        {"response_type": "tool_result", "data": {"tool_name": "search_knowledge", "results": [
            {"chunk_id": "c1", "knowledge_title": "Förmaksflimmer.md", "content": "Välj DOAK."},
            {"chunk_id": "c2", "knowledge_title": "Apixaban", "content": "2,5 mg två gånger dagligen"}]}},
        {"response_type": "tool_result", "data": {"tool_name": "read_document", "success": True}}]
    answer = 'Välj DOAK.<kb doc="1"/>\n\n> ⚠ 原文核对\n> - 没有附原文引用的段落 (1 段)'
    context, text, read_docs = ev.judge_input(events, answer)
    assert context == "[Förmaksflimmer.md]\nVälj DOAK.\n\n[Apixaban]\n2,5 mg två gånger dagligen"
    assert text == "Välj DOAK."
    assert read_docs, "read_document content is not in the events, so its flags may be false"


def test_report_lists_flagged_answers_and_keeps_verdicts(tmp_path):
    row = {"id": "q044", "lang": "sv", "type": "out-of-scope", "verdict": "review", "facts": [], "facts_found": [],
           "retrieval_rank": None, "reference_rank": None, "question": "Paxlovid vid eGFR 40?", "rewritten_query": None,
           "sources": [], "session_id": "s", "request_id": "r", "retrieved": [], "references": [], "answer": "300 mg",
           "judge_spans": ["300 mg"], "judge_read_docs": False}
    clean = dict(row, id="q007", judge_spans=[])
    failed = dict(row, id="q009", judge_spans=None)
    ev.write_report(tmp_path, [row, clean, failed], "kb", "", {}, [])
    report = (tmp_path / "report.md").read_text()
    assert "## Detector flags" in report
    assert '- q044 (review): "300 mg"' in report
    assert "- q009: not checked" in report
    assert "q007 (" not in report.split("## Detector flags")[1].split("## ")[0]
    assert row["verdict"] == "review"


def test_second_check_drops_a_flag_only_with_verbatim_evidence(monkeypatch):
    events = [{"response_type": "tool_result", "data": {"tool_name": "search_knowledge", "results": [
        {"chunk_id": "c1", "knowledge_title": "卷2-16", "content": "雷千虎却从江南段家手中将此次的英雄宴给拿了过来。  那曾放出豪言的段家家主段飞虹"}]}}]
    row = {"question": "那家家主叫什么？", "events": events,
           "answer": "从江南段家要来。\n家主是段飞虹。\n乾东城相识。\n他是乾东城人。"}
    monkeypatch.setattr(ev, "judge", lambda q, c, a: ["江南段家", "段飞虹", "乾东城", "乾东城"])
    asked, replies = [], {
        "从江南段家要来。": (True, "雷千虎却从江南段家手中将此次的英雄宴给拿了过来。那曾放出豪言"),
        "家主是段飞虹。": (True, "段家家主是段飞虹"),
        "乾东城相识。": (False, ""),
        "他是乾东城人。": None}
    monkeypatch.setattr(ev, "gate", lambda q, c, line, span: asked.append(line) or replies[line])
    ev.add_judgement(row)
    assert asked == ["从江南段家要来。", "家主是段飞虹。", "乾东城相识。", "他是乾东城人。"], "each equal span gets its own line"
    assert [g["kept"] for g in row["judge_gate"]] == [False, True, True, True], "dropped only with evidence in the passages"


def test_second_check_evidence_ignores_spacing_and_escapes_only():
    context, question = "[卷2]\n雷千虎却从江南段家手中。  那曾放出豪言\n\n[B12]\nVid B12-värde \\<250 pmol/L rekommenderas", "tio månader gamla barn"
    assert ev.gate_evidence_ok("雷千虎却从江南段家手中。那曾放出豪言", context, question)
    assert ev.gate_evidence_ok("Vid B12-värde <250 pmol/L", context, question)
    assert ev.gate_evidence_ok("雷千虎…那曾放出豪言", context, question)
    assert ev.gate_evidence_ok("tio månader", context, question)
    assert not ev.gate_evidence_ok("雷千虎从段家要来", context, question)
    assert not ev.gate_evidence_ok("", context, question)


def test_report_lists_what_the_second_check_kept_and_dropped(tmp_path):
    row = {"id": "q044", "lang": "sv", "type": "out-of-scope", "verdict": "review", "facts": [], "facts_found": [],
           "retrieval_rank": None, "reference_rank": None, "question": "Paxlovid vid eGFR 40?", "rewritten_query": None,
           "sources": [], "session_id": "s", "request_id": "r", "retrieved": [], "references": [], "answer": "300 mg",
           "judge_spans": ["300 mg", "Paxlovid"], "judge_read_docs": False,
           "judge_gate": [{"span": "300 mg", "kept": True, "evidence": ""}, {"span": "Paxlovid", "kept": False, "evidence": "Paxlovid"}]}
    all_dropped = dict(row, id="q007", verdict="pass", judge_spans=["2 extra"], judge_gate=[{"span": "2 extra", "kept": False, "evidence": "x"}])
    ev.write_report(tmp_path, [row, all_dropped], "kb", "", {}, [])
    flags = (tmp_path / "report.md").read_text().split("## Detector flags")[1].split("## ")[0]
    kept, dropped = flags.split("dropped by the second check")
    assert '- q044 (review): "300 mg"' in kept and "Paxlovid" not in kept and "q007" not in kept
    assert '- q044 (review): "Paxlovid"' in dropped and '- q007 (pass): "2 extra"' in dropped
