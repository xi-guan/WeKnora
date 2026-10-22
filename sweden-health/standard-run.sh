#!/bin/sh
# usage: sh sweden-health/standard-run.sh LABEL  (run from the repo root)
# runs both KBs' question sets 3 times with their agents as configured now; each run dir is listed in runs/standard-LABEL.list
label="${1:?usage: sh sweden-health/standard-run.sh LABEL}"
run() {
  runs=$1; shift
  # a failed run doesn't stop the rest
  uv run sweden-health/eval.py "$@" --note "$label" || { echo "✗ $runs run failed"; return; }
  ls -d "$runs"/2*/ | tail -1 | sed 's:/$::' >> "$runs/standard-$label.list"
}
for n in 1 2 3; do
  run sweden-health/runs --kb 66d50704-eb7c-4a86-86ac-81456523249c --agent builtin-smart-reasoning
  run zh-novel/runs --kb 2aecccb5-a9e9-472a-bfeb-406ccf809ec9 --agent c28ae801-49cb-4f7d-be75-d98dcafa6cfc \
    --questions zh-novel/eval/questions.yaml
done
