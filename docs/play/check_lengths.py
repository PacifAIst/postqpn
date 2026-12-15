# SPDX-License-Identifier: MIT
"""Checks docs/play/listing.md against Google Play's limits: app name 30
characters, short description 80, full description 4,000.

    python docs/play/check_lengths.py
"""
import pathlib
import re
import sys

LIMITS = [30, 80, 4000]  # name, short description, full description, per language
text = pathlib.Path(__file__).with_name("listing.md").read_text(encoding="utf-8")
ok = True
for lang in re.split(r"^## ", text, flags=re.M)[1:]:
    title = lang.splitlines()[0]
    # The three fields follow their bold headings; each runs to the next heading.
    fields = re.split(r"^\*\*[^*\n]+\*\*\s*$", lang, flags=re.M)[1:]
    for limit, field, name in zip(LIMITS, fields, ("name", "short", "full")):
        n = len(field.strip())
        flag = "OK " if n <= limit else "TOO LONG"
        ok &= n <= limit
        print(f"{flag} {title:24} {name:5} {n:5} / {limit}")
sys.exit(0 if ok else 1)
