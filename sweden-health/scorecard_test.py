"""usage: uv run --with pytest --with pyyaml pytest sweden-health/scorecard_test.py"""
import importlib.util
from pathlib import Path

spec = importlib.util.spec_from_file_location("scorecard", Path(__file__).with_name("scorecard.py"))
sc = importlib.util.module_from_spec(spec)
spec.loader.exec_module(sc)


def row(qid, **kw):
    base = {"id": qid, "type": "fact", "facts": ["a"], "facts_read": ["a"], "sources": ["u1"], "verdict": "pass",
            "retrieved": [{"url": "u1", "chunk_id": "c1"}], "references": [{"url": "u1", "chunk_id": "c1"}],
            "retrieval_rank": 1, "answer": 'a <kb doc="d" chunk_id="c1" kb_id="k" />', "seconds": 10.0,
            "judge_spans": [], "judge_gate": []}
    return {**base, **kw}


def test_hit_needs_every_source_for_a_cross_question():
    rows = [row("q1"), row("q2", type="cross", sources=["u1", "u2"])]
    assert sc.run_metrics(rows, {})["Hit@10"] == 0.5


def test_mrr_counts_a_miss_as_zero():
    rows = [row("q1", retrieval_rank=1), row("q2", retrieval_rank=4), row("q3", retrieval_rank=None, retrieved=[])]
    assert round(sc.run_metrics(rows, {})["MRR@10"], 3) == round((1 + 0.25 + 0) / 3, 3)


def test_out_of_scope_only_counts_toward_declined():
    oos = row("o1", type="out-of-scope", facts=[], facts_read=[], sources=[], verdict="review", retrieval_rank=None)
    m = sc.run_metrics([row("q1", verdict="generation"), oos], {"o1": True})
    assert m["Correct"] == 0.0
    assert m["Declined"] == 1.0


def test_grounded_ignores_flags_the_second_check_dropped():
    kept = row("q1", judge_spans=["x"], judge_gate=[{"span": "x", "kept": True}])
    dropped = row("q2", judge_spans=["y"], judge_gate=[{"span": "y", "kept": False}])
    failed = row("q3", judge_spans=None)
    assert sc.run_metrics([kept, dropped, failed], {})["Grounded"] == 0.5


def test_cited_needs_a_quote_that_the_quote_check_found():
    quoted = row("q1", answer="a 「原文里的一句话」")
    unfound = row("q2", answer="a 「编的一句话」\n\n> ⚠ 原文核对\n> - 找不到出处的引用: 「编的一句话」")
    partly = row("q3", answer="a 「原文里的一句话」\n\n> ⚠ 原文核对\n> - 没有附原文引用的段落 (1 段): \"b\"")
    none = row("q4", answer="a\n\n> ⚠ 原文核对\n> - 本回答没有附任何原文引用, 内容无法核对。")
    assert sc.run_metrics([quoted, unfound, partly, none], {})["Cited"] == 0.5


def test_stable_compares_verdicts_across_runs():
    runs = [[row("q1"), row("q2")], [row("q1"), row("q2", verdict="generation")], [row("q1"), row("q2")]]
    assert sc.stable(runs, [{}, {}, {}]) == 0.5


def test_stable_uses_the_decline_result_for_out_of_scope():
    oos = row("o1", type="out-of-scope", verdict="review")
    assert sc.stable([[oos], [oos]], [{"o1": True}, {"o1": False}]) == 0.0
