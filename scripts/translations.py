#!/usr/bin/env python3
"""Collects the text of the UI into quickshell/translations/template.json, and adds what is new to each language."""
import json
import pathlib
import re

root = pathlib.Path(__file__).resolve().parent.parent / "quickshell"
folder = root / "translations"
call = re.compile(r'I18n\.tr\("((?:\\.|[^"\\])*)"')

terms = set()
for path in root.rglob("*.qml"):
    if "DCommon" in path.parts:
        continue
    for found in call.findall(path.read_text()):
        terms.add(json.loads(f'"{found}"'))


def write(path, entries):
    path.write_text(json.dumps(entries, ensure_ascii=False, indent=2, sort_keys=True) + "\n")


write(folder / "template.json", {term: "" for term in terms})
for path in sorted(folder.glob("*.json")):
    if path.name == "template.json":
        continue
    known = json.loads(path.read_text())
    write(path, {term: known.get(term, "") for term in terms})
    done = sum(1 for term in terms if known.get(term))
    print(f"{path.stem}: {done} of {len(terms)} translated")
print(f"{len(terms)} texts")
