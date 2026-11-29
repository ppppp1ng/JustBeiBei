#!/usr/bin/env python3
"""Build a compact English headword -> Wikimedia Commons filename index.

Source: English Wiktionary (Kaikki.org extract). Audio files live on
Wikimedia Commons and are typically CC BY-SA 4.0.
"""
from __future__ import annotations

import gzip
import json
import re
from pathlib import Path

DUMP = Path("/tmp/wiktionary/en-dictionary.jsonl.gz")
OUT = Path("/home/box/projects/justbeibei/data/wiktionary-audio.json.gz")


def score(sound: dict) -> int:
    audio = (sound.get("audio") or "").strip()
    if not audio:
        return -1
    low = audio.lower()
    if not low.endswith((".ogg", ".oga", ".wav", ".flac", ".mp3")):
        return -1
    if any(x in low for x in ("hyphenation", "rhymes", "-letter-", "phoneme", "iso 639")):
        return -1
    tags = " ".join((sound.get("tags") or []) + (sound.get("raw_tags") or [])).lower()
    blob = tags + " " + low
    if any(x in blob for x in ("sinological", "pinyin", "cantonese", "mandarin")):
        if "en-" not in low and "english" not in blob:
            return -1
    s = 0
    if re.search(r"en[-_]us", low) or "general-american" in tags or "general american" in tags:
        s += 120
    elif "american" in tags and "south american" not in tags:
        s += 110
    if re.search(r"en[-_](uk|gb)", low) or "received-pronunciation" in tags:
        s += 90
    elif "british" in tags or "uk" in tags.split():
        s += 85
    if low.startswith("en-") or low.startswith("en_"):
        s += 25
    if "lingua libre" in tags or low.startswith("ll-q1860"):
        s += 15
    if s == 0:
        if "english" in tags or "-en-" in low:
            s = 10
        else:
            s = 5
    return s


def main() -> None:
    best: dict[str, tuple[int, str]] = {}
    with gzip.open(DUMP, "rt", encoding="utf-8") as f:
        for line in f:
            if not line.strip():
                continue
            try:
                obj = json.loads(line)
            except json.JSONDecodeError:
                continue
            if (obj.get("lang_code") or "") != "en" and (obj.get("lang") or "") != "English":
                continue
            word = (obj.get("word") or "").strip()
            if not word:
                continue
            top = None
            for sound in obj.get("sounds") or []:
                sc = score(sound)
                if sc < 0:
                    continue
                cand = (sc, (sound.get("audio") or "").strip())
                if top is None or cand[0] > top[0]:
                    top = cand
            if top is None:
                continue
            key = word.lower()
            if key not in best or top[0] > best[key][0]:
                best[key] = top
    index = {k: v[1] for k, v in best.items()}
    raw = json.dumps(index, ensure_ascii=False, separators=(",", ":")).encode("utf-8")
    OUT.write_bytes(gzip.compress(raw, compresslevel=9))
    print("wrote", OUT, "words", len(index), "bytes", OUT.stat().st_size)


if __name__ == "__main__":
    main()
