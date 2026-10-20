"""Per question: answer reference count, graph refs, and which expected chapters arrived only via graph."""
import json
import sys


for path in sys.argv[1:]:
    print(path.split("/")[-2])
    for line in open(path):
        r = json.loads(line)
        ev = [e for e in r["events"] if isinstance(e, dict) and e.get("response_type") == "references"]
        # knowledge_references repeats the list with match_type flattened to 0; data.references has the real one
        refs = {o.get("id") or o.get("chunk_id"): o for o in ((ev[-1].get("data") or {}).get("references") or [] if ev else [])}
        title = lambda o: o.get("knowledge_title") or o.get("title")
        normal = {title(o) for o in refs.values() if o["match_type"] != 6}
        graph = {title(o) for o in refs.values() if o["match_type"] == 6}
        only_graph = sorted(t for t in graph - normal if t in r["sources"])
        n_graph = sum(1 for o in refs.values() if o["match_type"] == 6)
        print(f"  {r['id']} {r['verdict']:<10} refs={len(refs):<3} graph={n_graph:<2} expected_only_via_graph={only_graph}")
