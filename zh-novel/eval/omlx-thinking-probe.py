"""Send one question straight to omlx with each thinking switch; print reasoning size, tokens and time. Never prints the key.

usage (from the repo root, the key comes from .env): uv run --env-file .env zh-novel/eval/omlx-thinking-probe.py
"""
import json
import os
import time
import urllib.request

URL = "http://localhost:8200/v1/chat/completions"
MODEL = "Qwen3.6-35B-A3B-oQ4e-mtp"
QUESTION = "笼子里有鸡和兔共 35 只, 脚共 94 只。鸡和兔各几只? 只回答两个数字。"
VARIANTS = {
    "nothing sent": {},
    "reasoning_effort=low": {"reasoning_effort": "low"},
    "reasoning_effort=high": {"reasoning_effort": "high"},
    "enable_thinking=false": {"chat_template_kwargs": {"enable_thinking": False}},
    "enable_thinking=true": {"chat_template_kwargs": {"enable_thinking": True}},
}

for name, extra in VARIANTS.items():
    body = {"model": MODEL, "messages": [{"role": "user", "content": QUESTION}], "max_tokens": 4096, **extra}
    req = urllib.request.Request(URL, json.dumps(body).encode(), {
        "Content-Type": "application/json", "Authorization": "Bearer " + os.environ["OMLX_API_KEY"]})
    start = time.time()
    with urllib.request.urlopen(req, timeout=600) as resp:
        out = json.load(resp)
    msg = out["choices"][0]["message"]
    reasoning = msg.get("reasoning_content") or msg.get("reasoning") or ""
    answer = (msg.get("content") or "").strip().replace("\n", " ")
    print(f"{name:<24} {time.time() - start:6.1f}s  completion_tokens={out.get('usage', {}).get('completion_tokens')}"
          f"  reasoning_chars={len(reasoning)}  answer={answer[:40]!r}", flush=True)
