"""Ask one question through Quick Answer at each reasoning effort; print streamed text size per event type, time and facts hit.

usage: python3 effort-probe.py [level ...]   (default: off auto minimal low medium high)
"""
import json
import os
import subprocess
import sys
import tempfile
import time

CLI = "/Users/xig/coaster/oss/WeKnora/cli/bin/weknora"
KB = "2aecccb5-a9e9-472a-bfeb-406ccf809ec9"
# g006: two hops, so thinking has something to work on
Q = "萧瑟在雪月城拜的师父是谁？这位师父的女儿后来成了新一代天启四守护中的哪一位？"
FACTS = ["司空长风", "司空千落", "朱雀"]
LEVELS = sys.argv[1:] or ["off", "auto", "minimal", "low", "medium", "high"]


def api(path, body):
    with tempfile.NamedTemporaryFile("w", suffix=".json", delete=False) as f:
        json.dump(body, f, ensure_ascii=False)
    try:
        return subprocess.run([CLI, "api", path, "--input", f.name, "--format", "text"],
                              capture_output=True, text=True, check=True).stdout
    finally:
        os.unlink(f.name)


for level in LEVELS:
    sid = json.loads(api("/api/v1/sessions", {"title": f"effort probe {level}"}))["data"]["id"]
    start = time.time()
    raw = api(f"/api/v1/knowledge-chat/{sid}", {
        "query": Q, "knowledge_base_ids": [KB], "agent_id": "builtin-quick-answer",
        "reasoning_effort": level, "disable_title": True, "channel": "api"})
    secs = time.time() - start
    sizes, answer = {}, ""
    for line in raw.splitlines():
        if not line.startswith("data:"):
            continue
        try:
            ev = json.loads(line[5:])
        except ValueError:
            continue
        kind, text = ev.get("response_type", "?"), ev.get("content") or ""
        if text:
            sizes[kind] = sizes.get(kind, 0) + len(text)
        if kind == "answer":
            answer += text
    hit = [f for f in FACTS if f in answer]
    print(f"{level:<8} {secs:6.1f}s  chars={sizes}  facts={len(hit)}/{len(FACTS)}  session={sid}", flush=True)
