#!/usr/bin/env python3
"""Fusionne des traductions dans <dir>/{fr,nl,en}.json.
Entrée : un fichier Python définissant T = {clé: (fr, nl, en)}.
Usage : python3 tools/i18nmerge.py <dossier_locales> <fichier.py>"""
import json, os, sys
d, src = sys.argv[1], sys.argv[2]
ns = {}
exec(open(src, encoding="utf-8").read(), ns)
T = ns["T"]
os.makedirs(d, exist_ok=True)
for i, lang in enumerate(["fr", "nl", "en"]):
    p = os.path.join(d, lang + ".json")
    cur = json.load(open(p, encoding="utf-8")) if os.path.exists(p) else {}
    for k, v in T.items():
        assert len(v) == 3, k
        cur[k] = v[i]
    json.dump(cur, open(p, "w", encoding="utf-8"), ensure_ascii=False, indent=1, sort_keys=True)
    open(p, "a").write("\n")
print(f"{len(T)} clés fusionnées dans {d}")
