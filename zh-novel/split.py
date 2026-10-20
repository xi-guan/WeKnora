# /// script
# requires-python = ">=3.12"
# ///
"""Split the novel into one markdown file per chapter so citations and eval verdicts point at a chapter.

usage: uv run zh-novel/split.py PATH/少年歌行.txt

  corpus/卷N-NN 第X章 标题.md   one file per chapter; the file name is the title WeKnora shows in citations
  corpus/卷0-00 简介.md          everything before the first chapter
"""

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent
VOLUME = re.compile(r"^少年歌行([0-9])\s*$")
# one heading (卷1 第二十章) is indented like body text, so a short line is what tells headings apart
CHAPTER = re.compile(r"^\s*(第[0-9一二三四五六七八九十百千零]+章)\s*(.{0,30})$")


def main():
    text = Path(sys.argv[1]).read_text(encoding="utf-8")
    out = ROOT / "corpus"
    out.mkdir(exist_ok=True)
    chapters, volume, current = [], 0, {"name": "卷0-00 简介", "lines": []}
    for line in text.splitlines():
        if m := VOLUME.match(line):
            volume = int(m.group(1))
            continue
        if m := CHAPTER.match(line):
            chapters.append(current)
            index = sum(1 for c in chapters if c["name"].startswith(f"卷{volume}-")) + 1
            current = {"name": f"卷{volume}-{index:02d} {m.group(1)} {m.group(2).strip()}".strip(), "lines": []}
            continue
        if line.strip():
            current["lines"].append(line.strip())
    chapters.append(current)

    for c in chapters:
        heading = "少年歌行 " + c["name"].split(" ", 1)[0].split("-")[0] + " " + c["name"].split(" ", 1)[-1]
        # blank line between paragraphs so the chunker can split on paragraph boundaries
        (out / f"{c['name']}.md").write_text(f"# {heading}\n\n" + "\n\n".join(c["lines"]) + "\n", encoding="utf-8")
    per_volume = {}
    for c in chapters:
        v = c["name"].split("-")[0]
        per_volume[v] = per_volume.get(v, 0) + 1
    body = sum(len("".join(c["lines"])) for c in chapters)
    print(f"✓ {len(chapters)} files in {out.relative_to(ROOT.parent)}; per volume {per_volume}; body chars {body}")


if __name__ == "__main__":
    main()
