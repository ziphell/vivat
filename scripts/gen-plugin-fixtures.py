#!/usr/bin/env python3
"""Generate test fixtures (plugin-packages/<id>/manifest.json + <id>.yingce-plugin zips)
from the canonical manifests in internal/manifests/*/manifest.json.

The .yingce-plugin zip is the packaging format the (影策-derived) protocol tests expect:
manifest.json + README.md + docs/interface.md.  The two markdown files are recovered by
splitting manifest.documentation on the "\n\n---\n\n" separator used when the manifest was built.
"""
import json, os, sys, zipfile
from pathlib import Path

root = Path(__file__).resolve().parent.parent
src = root / "internal" / "manifests"
out = root / "plugin-packages"
out.mkdir(exist_ok=True)
SEP = "\n\n---\n\n"
n = 0
for mf in sorted(src.glob("*/manifest.json")):
    pid = mf.parent.name
    raw = mf.read_bytes()
    m = json.loads(raw.decode("utf-8"))
    doc = m.get("documentation") or ""
    if SEP in doc:
        readme, iface = doc.split(SEP, 1)
    else:
        readme, iface = doc, doc
    (out / pid).mkdir(exist_ok=True)
    (out / pid / "manifest.json").write_bytes(raw)
    zpath = out / f"{pid}.yingce-plugin"
    with zipfile.ZipFile(zpath, "w", zipfile.ZIP_DEFLATED) as z:
        z.writestr("manifest.json", raw)
        z.writestr("README.md", readme.encode("utf-8"))
        z.writestr("docs/interface.md", iface.encode("utf-8"))
    n += 1
print(f"wrote {n} packages to {out}")
