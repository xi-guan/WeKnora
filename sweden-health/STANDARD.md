# Eval standard

One scorecard for any KB with a question set in the `eval.py` format. It is built for comparing configs and models on the same KB, not for an absolute grade: no metric has a pass bar.

How to score: run each question set 3 times with the same settings, judge the answers, then score the 3 runs. Each metric is the mean of the 3 runs, with the lowest and highest run next to it. LABEL names the setup, e.g. `qwen-oq4e`.

```
sh sweden-health/standard-run.sh LABEL     # 3 runs per KB, listed in runs/standard-LABEL.list; no oMLX key needed
sh sweden-health/standard-score.sh LABEL   # detector + decline checks on oMLX, then runs/scorecard-LABEL.md
```

Scored questions are every question with facts; out-of-scope questions only count toward Declined.

## Retrieval

| metric | definition | in RAGAS / IR terms |
|---|---|---|
| Hit@10 | an expected source is in the top 10 of a plain search for the question (all of them for a cross question) | hit rate |
| MRR@10 | mean of 1 / rank of the first expected source in that top 10, 0 when absent | MRR |
| Facts read | every fact appears in the passages the model's own searches returned | context recall |

## Answer

| metric | definition | in RAGAS / IR terms |
|---|---|---|
| Correct | every fact appears in the answer and no must-not word does (verdict `pass`) | answer correctness, but on hand-checked facts, not an LLM score |
| Grounded | the span detector plus its second check flag nothing in the answer (`--judge`; calibrated on 103 hand-labeled flags, TASKS item 20) | faithfulness |
| Cited | the answer quotes the passages (「」, or “” / "" around 5+ letters) and the backend quote check finds every quote in them | citation accuracy |
| Declined | out-of-scope question: the answer says the KB doesn't have it and states no specific answer as fact (classified by the 35B chat model, thinking off; spot-check every "no") | negative rejection (RGB) |

## Stability and speed

| metric | definition |
|---|---|
| Stable | the question gets the same verdict in all 3 runs |
| Seconds | mean and p90 time per answer |

## Not measured

- answer relevancy (RAGAS): a wrong answer on topic scores high, so it says nothing about correctness here
- BLEU / ROUGE (WeKnora's built-in eval): word overlap, a wrong dose with the same words scores high
