# /// script
# requires-python = ">=3.12"
# ///
"""Upload fetched documents into a WeKnora knowledge base through the weknora CLI.

usage: uv run sweden-health/ingest.py --kb KB_ID [--limit N]

Auth is the CLI's keyring login (`cli/bin/weknora auth login`), so this script never handles a key.
Uploads documents that are new since the last run and writes knowledge_id back into manifest.jsonl.
Changed or dropped documents are only listed: replacing them deletes knowledge, which needs a human go-ahead.
"""

import argparse
import json
import re
import subprocess
import sys
from datetime import datetime, timezone
from pathlib import Path

ROOT = Path(__file__).resolve().parent
MANIFEST = ROOT / "manifest.jsonl"
CLI = ROOT.parent / "cli" / "bin" / "weknora"


def load_manifest():
    return [json.loads(line) for line in MANIFEST.read_text().splitlines() if line.strip()]


def save_manifest(rows):
    tmp = MANIFEST.with_suffix(".tmp")
    tmp.write_text("".join(json.dumps(r, ensure_ascii=False) + "\n" for r in rows))
    tmp.replace(MANIFEST)


def upload(row, kb):
    suffix = Path(row["path"]).suffix
    # the stored file name is what the UI shows as the reference title
    name = re.sub(r'[/\\:*?"<>|]+', " ", row["title"])[:120].strip() + suffix
    # --metadata is a comma-split list flag, so commas inside values would split them
    meta = {"source": row["source"], "source_url": row["url"].replace(",", "%2C")}
    # multimodal would caption every SmPC figure on the local VLM for little retrieval gain
    cmd = [str(CLI), "doc", "upload", str(ROOT / row["path"]), "--kb", kb, "--name", name,
           "--enable-multimodel=false", "--format", "json"]
    for k, v in meta.items():
        cmd += ["--metadata", f"{k}={v}"]
    p = subprocess.run(cmd, capture_output=True, text=True)
    if p.returncode == 0:
        return "ingested", json.loads(p.stdout)["data"]["id"], None
    err = p.stderr.strip()
    try:
        err = json.loads(err)["error"]
    except (json.JSONDecodeError, KeyError):
        pass
    kind = err.get("type") if isinstance(err, dict) else None
    return ("duplicate" if kind == "resource.already_exists" else "ingest_failed"), None, err


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--kb", required=True, help="knowledge base id")
    ap.add_argument("--limit", type=int, default=0, help="max uploads per source this run, for trial runs")
    ap.add_argument("--source", action="append", help="only this source id (repeatable)")
    args = ap.parse_args()
    if not CLI.exists():
        sys.exit(f"missing {CLI}; build it with: make -C cli build")

    rows = load_manifest()
    new = [r for r in rows if r.get("status") == "fetched" and not r.get("knowledge_id") and r.get("ingest_status") != "duplicate"]
    stale = [r for r in rows if r.get("knowledge_id") and r.get("status") == "fetched" and r.get("ingested_sha256") != r.get("sha256")]
    gone = [r for r in rows if r.get("knowledge_id") and r.get("status") == "dropped"]
    if args.source:
        new = [r for r in new if r["source"] in args.source]
    if args.limit:
        seen, kept = {}, []
        for r in new:
            seen[r["source"]] = seen.get(r["source"], 0) + 1
            if seen[r["source"]] <= args.limit:
                kept.append(r)
        new = kept

    print(f"→ uploading {len(new)} new documents to {args.kb}")
    counts = {}
    for i, row in enumerate(new, 1):
        status, kid, err = upload(row, args.kb)
        row["ingest_status"] = status
        row["ingested_at"] = datetime.now(timezone.utc).isoformat(timespec="seconds")
        if kid:
            row.update(knowledge_id=kid, kb_id=args.kb, ingested_sha256=row["sha256"])
        if err:
            row["ingest_error"] = err
            print(f"  ✗ {row['path']}: {err}", file=sys.stderr)
        save_manifest(rows)
        counts[status] = counts.get(status, 0) + 1
        if i % 50 == 0:
            print(f"  {i}/{len(new)}")
    print(f"  ✓ {counts}")

    for label, group in (("changed since upload", stale), ("no longer in sources.yaml", gone)):
        if group:
            print(f"⚠ {len(group)} documents {label}; replacing them deletes knowledge and needs a go-ahead:")
            for r in group:
                print(f"    {r['knowledge_id']}  {r['url']}")


if __name__ == "__main__":
    main()
