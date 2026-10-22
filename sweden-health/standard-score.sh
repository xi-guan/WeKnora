#!/bin/sh
# usage: sh sweden-health/standard-score.sh LABEL  (run from the repo root; needs .env.local for the oMLX checks)
# judges every run in runs/standard-LABEL.list for both KBs, then writes runs/scorecard-LABEL.md
label="${1:?usage: sh sweden-health/standard-score.sh LABEL}"
score() {
  kb=$1 questions=$2 runs=$3
  list="$runs/standard-$label.list"
  [ -s "$list" ] || { echo "✗ no $list; sweden-health/standard-run.sh writes it"; return; }
  dirs=$(cat "$list")
  for d in $dirs; do
    uv run --env-file .env --env-file .env.local sweden-health/eval.py --kb "$kb" --questions "$questions" --rescore "$d" --judge --note "$label"
  done
  # shellcheck disable=SC2086
  uv run --env-file .env --env-file .env.local sweden-health/scorecard.py $dirs --out "$runs/scorecard-$label.md"
}
score 66d50704-eb7c-4a86-86ac-81456523249c sweden-health/eval/questions.yaml sweden-health/runs
score 2aecccb5-a9e9-472a-bfeb-406ccf809ec9 zh-novel/eval/questions.yaml zh-novel/runs
