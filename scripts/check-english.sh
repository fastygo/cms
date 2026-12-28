#!/usr/bin/env bash
set -euo pipefail
python3 -c '
import re, sys
from pathlib import Path
cyr = re.compile(r"[\u0400-\u04FF]")
bad = [str(p) for p in Path(".").rglob("*") if ".git" not in p.parts and p.is_file() and cyr.search(p.read_text(encoding="utf-8", errors="ignore"))]
if bad:
    print("Non-English (Cyrillic) text found in:", bad)
    sys.exit(1)
print("OK: English-only check passed.")
'
