# /// script
# requires-python = ">=3.12"
# dependencies = ["httpx", "trafilatura", "protego", "pyyaml", "markdownify"]
# ///
"""Fetch the corpus defined in sources.yaml into corpus/, recording every request.

usage: uv run sweden-health/fetch.py [SOURCE_ID ...] [--limit N] [--refresh]

  corpus/<source>/<name>.md|.pdf  fetched documents (gitignored)
  manifest.jsonl                  one row per document: url, path, sha256, fetched_at
  access-log.jsonl                one row per HTTP request, robots.txt and sitemaps included
"""

import argparse
import gzip
import hashlib
import json
import re
import sys
import time
import xml.etree.ElementTree as ET
from datetime import datetime, timezone
from pathlib import Path
from urllib.parse import unquote, urljoin, urlparse

import httpx
import trafilatura
import yaml
from markdownify import markdownify
from protego import Protego

ROOT = Path(__file__).resolve().parent
CORPUS = ROOT / "corpus"
MANIFEST = ROOT / "manifest.jsonl"
ACCESS_LOG = ROOT / "access-log.jsonl"


def now():
    return datetime.now(timezone.utc).isoformat(timespec="seconds")


class Fetcher:
    def __init__(self, user_agent, min_interval):
        self.ua = user_agent
        self.min_interval = min_interval
        # 1177 för vårdpersonal redirects to a profession selection and needs the cookie it sets
        self.client = httpx.Client(headers={"User-Agent": user_agent}, follow_redirects=True, timeout=120)
        self.robots = {}
        self.last = {}
        self.log = ACCESS_LOG.open("a")

    def record(self, url, purpose, status):
        self.log.write(json.dumps({"ts": now(), "url": url, "purpose": purpose, "status": status}, ensure_ascii=False) + "\n")
        self.log.flush()

    def _throttle(self, host, delay):
        gap = time.monotonic() - self.last.get(host, 0.0)
        if gap < delay:
            time.sleep(delay - gap)
        self.last[host] = time.monotonic()

    def _request(self, url, purpose, delay):
        for attempt in range(3):
            self._throttle(urlparse(url).netloc, delay)
            try:
                r = self.client.get(url)
            except httpx.HTTPError as e:
                self.record(url, purpose, f"error: {e.__class__.__name__}")
                return None
            self.record(url, purpose, r.status_code)
            if r.status_code != 429:
                return r
            # 1177 rate-limits even at 1 req/s; back off as told before retrying
            retry_after = r.headers.get("Retry-After", "")
            time.sleep(int(retry_after) if retry_after.isdigit() else 60)
            delay *= 2
        return r

    def _rules(self, url):
        u = urlparse(url)
        origin = f"{u.scheme}://{u.netloc}"
        if origin not in self.robots:
            r = self._request(origin + "/robots.txt", "robots", self.min_interval)
            self.robots[origin] = Protego.parse(r.text if r is not None and r.status_code == 200 else "")
        return self.robots[origin]

    def get(self, url, purpose):
        """returns None when robots.txt disallows the url or the request fails"""
        rules = self._rules(url)
        if not rules.can_fetch(url, self.ua):
            self.record(url, purpose, "robots-disallowed")
            return None
        return self._request(url, purpose, max(self.min_interval, rules.crawl_delay(self.ua) or 0))


def discover_sitemap(f, src):
    pending, urls = [src["sitemap"]], []
    while pending:
        r = f.get(pending.pop(), "discover")
        if r is None or r.status_code != 200:
            continue
        body = gzip.decompress(r.content) if r.url.path.endswith(".gz") else r.content
        root = ET.fromstring(body)
        locs = [el.text.strip() for el in root.iter() if el.tag.endswith("loc") and el.text]
        if root.tag.endswith("sitemapindex"):
            pending += locs
        else:
            urls += [urljoin(str(r.url), loc) for loc in locs]
    pattern = re.compile(src["include"])
    return [{"url": u} for u in dict.fromkeys(urls) if pattern.search(u)]


def discover_index(f, src):
    r = f.get(src["index"], "discover")
    if r is None or r.status_code != 200:
        return []
    pattern = re.compile(src["include"])
    hrefs = (urljoin(src["index"], h) for h in re.findall(r'href="([^"#?]+)"', r.text))
    return [{"url": u} for u in dict.fromkeys(hrefs) if pattern.search(u)]


def _loose(name):
    # folds English INN spellings onto Swedish ones: diclofenac -> diklofenak, omeprazole -> omeprazol
    s = name.lower()
    for a, b in (("ph", "f"), ("ch", "k"), ("th", "t"), ("c", "k"), ("y", "i")):
        s = s.replace(a, b)
    return re.sub(r"[^a-zåäö]", "", s)


def discover_lv_index(f, src):
    r = f.get(src["index"], "discover")
    if r is None or r.status_code != 200:
        return []
    docs = []
    for el in ET.fromstring(r.content).iter("DocumentList"):
        d = {c.tag: (c.text or "").strip() for c in el}
        if d.get("Typ") == "SmPC" and d.get("Språk") == "Svensk" and " vet." not in d.get("DokumentNamn", ""):
            docs.append(d)
    picked = []
    for entry in src["substances"]:
        substance, brands = next(iter(entry.items())) if isinstance(entry, dict) else (entry, [])
        keys = [_loose(substance).rstrip("e")] + [_loose(b) for b in brands]
        hits = [d for d in docs if any(_loose(d["ProduktNamn"]).startswith(k) for k in keys)]
        if not hits:
            print(f"  ⚠ no SmPC matched {substance}", file=sys.stderr)
            continue
        best = max(hits, key=lambda d: d.get("DennaVersionGodkänd", ""))
        picked.append({"url": best["DokumentLänk"], "title": f"{substance}: {best['ProduktNamn']} (SmPC)",
                       "name": substance, "product_url": best.get("ProduktLänk", "")})
    return picked


DISCOVER = {"urls": lambda f, src: [{"url": u} for u in src["urls"]],
            "sitemap": discover_sitemap, "index": discover_index, "lv-index": discover_lv_index}


def slug(url):
    parts = [p for p in urlparse(url).path.split("/") if p]
    base = re.sub(r"[^a-z0-9åäö-]+", "-", unquote(parts[-1] if parts else "index").lower()).strip("-")
    return f"{base[:80]}-{hashlib.sha1(url.encode()).hexdigest()[:6]}"


def to_markdown(html, url, mode, fetched_at):
    if mode == "full":
        html = re.sub(r"(?is)<(style|script)\b.*?</\1>", "", html)
        body = markdownify(html, heading_style="ATX")
        title = (re.search(r"(?is)<h2[^>]*>(.*?)</h2>", html) or re.search(r"(?is)<title>(.*?)</title>", html))
        title = re.sub(r"<[^>]+>", "", title.group(1)).strip() if title else url
    else:
        body = trafilatura.extract(html, output_format="markdown", include_tables=True) or ""
        meta = trafilatura.extract_metadata(html)
        title = (meta.title if meta and meta.title else url).strip()
    body = re.sub(r"\n{3,}", "\n\n", body).strip()
    first, _, rest = body.partition("\n")
    if first.lstrip("#").strip() == title:
        body = rest.strip()
    # the source line sits in the first chunk so answers can cite the page
    return title, f"# {title}\n\nKälla: {url}\nHämtad: {fetched_at[:10]}\n\n{body}\n"


def load_manifest():
    if not MANIFEST.exists():
        return {}
    rows = (json.loads(line) for line in MANIFEST.read_text().splitlines() if line.strip())
    return {row["url"]: row for row in rows}


def save_manifest(manifest):
    tmp = MANIFEST.with_suffix(".tmp")
    tmp.write_text("".join(json.dumps(r, ensure_ascii=False) + "\n" for r in manifest.values()))
    tmp.replace(MANIFEST)


def fetch_source(f, src, manifest, limit, refresh):
    print(f"→ {src['id']}: discovering")
    items = DISCOVER[src["kind"]](f, src)
    if limit:
        items = items[:limit]
    else:
        # a narrowed include filter must not leave old documents behind for ingest
        wanted = {i["url"] for i in items}
        for row in manifest.values():
            if row.get("source") == src["id"] and row["url"] not in wanted:
                row["status"] = "dropped"
        save_manifest(manifest)
    print(f"  {len(items)} documents")
    counts = {"fetched": 0, "skipped": 0, "failed": 0}
    for item in items:
        url = item["url"]
        row = manifest.get(url, {})
        if row.get("path") and (ROOT / row["path"]).exists() and not refresh:
            row["status"] = "fetched"
            counts["skipped"] += 1
            continue
        r = f.get(url, "document")
        if r is None or r.status_code != 200:
            counts["failed"] += 1
            manifest[url] = {**row, "source": src["id"], "url": url, "status": "failed",
                             "http_status": None if r is None else r.status_code, "fetched_at": now()}
            save_manifest(manifest)
            continue
        fetched_at = now()
        out_dir = CORPUS / src["id"]
        out_dir.mkdir(parents=True, exist_ok=True)
        if src["extract"] == "pdf":
            data, title = r.content, item.get("title", url)
            path = out_dir / f"{slug(item.get('name', url))}.pdf"
        else:
            title, text = to_markdown(r.text, url, src["extract"], fetched_at)
            data = text.encode()
            path = out_dir / f"{slug(url)}.md"
        path.write_bytes(data)
        manifest[url] = {**row, "source": src["id"], "url": url, "final_url": str(r.url), "title": title,
                         "path": str(path.relative_to(ROOT)), "sha256": hashlib.sha256(data).hexdigest(),
                         "bytes": len(data), "fetched_at": fetched_at, "status": "fetched", "http_status": 200,
                         **({"product_url": item["product_url"]} if item.get("product_url") else {})}
        save_manifest(manifest)
        counts["fetched"] += 1
    print(f"  ✓ fetched {counts['fetched']}, skipped {counts['skipped']} (already on disk), failed {counts['failed']}")


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("sources", nargs="*", help="source ids from sources.yaml (default: all)")
    ap.add_argument("--limit", type=int, default=0, help="max documents per source, for trial runs")
    ap.add_argument("--refresh", action="store_true", help="re-download documents already on disk")
    args = ap.parse_args()
    cfg = yaml.safe_load((ROOT / "sources.yaml").read_text())
    known = {s["id"]: s for s in cfg["sources"]}
    unknown = set(args.sources) - known.keys()
    if unknown:
        sys.exit(f"unknown source: {', '.join(sorted(unknown))}; known: {', '.join(known)}")
    f = Fetcher(cfg["user_agent"], cfg["min_interval"])
    manifest = load_manifest()
    for sid in args.sources or known:
        fetch_source(f, known[sid], manifest, args.limit, args.refresh)


if __name__ == "__main__":
    main()
