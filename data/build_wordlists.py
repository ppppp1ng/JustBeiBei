#!/usr/bin/env python3
"""Build CET-4/CET-6 wordbooks from the official 2016 syllabus + open dictionaries.

Sources / licenses (all clearly open, attributed in-app):
- Word forms: 《全国大学英语四、六级考试大纲（2016年修订版）》
- Chinese glosses & IPA: 中文维基词典 / 英语维基词典 (Kaikki extracts), CC BY-SA 4.0
- Fallback Chinese glosses: CC-CEDICT, CC BY-SA 4.0
"""
from __future__ import annotations

import json
import re
import gzip
from pathlib import Path

from opencc import OpenCC

RAW = Path("/home/box/projects/justbeibei/data/official_words_raw.json")
WIKT_ZH = "/tmp/wiktionary/zh-extract.jsonl.gz"
WIKT_EN = "/tmp/wiktionary/en-dictionary.jsonl.gz"
CEDICT = "/tmp/wiktionary/cedict.txt.gz"
OUT_DIR = Path("/home/box/projects/justbeibei/data")

CC = OpenCC("t2s")

POS_MAP = {
    "名词": "n.", "名詞": "n.", "noun": "n.",
    "动词": "v.", "動詞": "v.", "verb": "v.",
    "形容词": "adj.", "形容詞": "adj.", "adjective": "adj.", "adj": "adj.",
    "副词": "adv.", "副詞": "adv.", "adverb": "adv.", "adv": "adv.",
    "介词": "prep.", "介詞": "prep.", "preposition": "prep.", "prep": "prep.",
    "连词": "conj.", "連詞": "conj.", "conjunction": "conj.", "conj": "conj.",
    "代词": "pron.", "代詞": "pron.", "pronoun": "pron.", "pron": "pron.",
    "感叹词": "int.", "感嘆詞": "int.", "interjection": "int.", "intj": "int.",
    "数词": "num.", "數詞": "num.", "numeral": "num.", "num": "num.",
    "冠词": "art.", "冠詞": "art.", "article": "art.",
    "缩写": "abbr.", "縮寫": "abbr.", "abbreviation": "abbr.",
    "短语": "phr.", "phrase": "phr.",
}

LOW_POS = {"name", "character", "symbol", "particle", "contraction"}
LOW_GLOSS = ("姓氏", "地名", "字母", "英语字母", "英語字母")


def tidy_form(s: str) -> str:
    s = (s or "").replace("★", "").replace("\u3000", "").strip()
    if s in {"词", "词表"}:
        return ""
    s = s.replace("\U001001b3", "'")
    s = s.replace("．", ".")
    s = re.sub(r"\s*[１２３1-9]\s*(?=/)", "", s)
    s = re.sub(r"\s*[１２３1-9]$", "", s)
    s = re.sub(r"\(\s+", "(", s)
    s = re.sub(r"\s+\)", ")", s)
    s = re.sub(r"\s+", " ", s)
    s = re.sub(r"(?<!/)Ｇ", "-", s)
    s = s.replace("/Ｇ", "/-")
    return s.strip(" \t-")


def hanging_candidates(left: str, suffix: str) -> list[str]:
    out = []
    suffix = suffix.lstrip("-")
    if not suffix or not left:
        return out
    for i in range(len(left), 1, -1):
        cand = left[:i] + suffix
        if cand != left and abs(len(cand) - len(left)) <= 4 and cand not in out:
            out.append(cand)
    return out


def expand_slash_display(form: str, attested: set[str]) -> str:
    if "/-" not in form:
        return form
    left, _, right = form.partition("/")
    cands = hanging_candidates(left, right)
    low_att = {a.lower() for a in attested}
    for c in cands:
        if c.lower() in low_att:
            return f"{left}/{c}"
    best = None
    suffix = right.lstrip("-")
    for i in range(len(left), 1, -1):
        cand = left[:i] + suffix
        if cand == left:
            continue
        score = (-abs(len(suffix) - (len(left) - i)), i)
        if best is None or score > best[0]:
            best = (score, cand)
    return f"{left}/{best[1]}" if best else form


def lookup_keys(form: str) -> list[str]:
    keys: list[str] = []

    def add(x: str):
        x = (x or "").strip().lower().replace("’", "'").replace("‘", "'")
        if x and x not in keys:
            keys.append(x)
            if "'" in x:
                add(x.replace("'", ""))
            if x.endswith(".") and len(x) > 2:
                add(x[:-1])

    add(form)
    if "/" in form:
        left, _, right = form.partition("/")
        add(left)
        if right.startswith("-"):
            for c in hanging_candidates(left, right):
                add(c)
        else:
            add(right)
    if "(" in form and ")" in form:
        add(re.sub(r"\([^)]*\)", "", form))
        add(re.sub(r"[()]", "", form))
        m = re.match(r"^([^(]+)\(([^)]+)\)(.*)$", form)
        if m:
            add(m.group(1) + m.group(3))
            add(m.group(1) + m.group(2) + m.group(3))
    if form.lower().startswith("coup"):
        add("coup d'etat")
        add("coup d'état")
        add("coup")
    return keys


def merge_split_tokens(tokens: list[str]) -> list[str]:
    out: list[str] = []
    i = 0
    while i < len(tokens):
        t = tokens[i]
        nxt = tokens[i + 1] if i + 1 < len(tokens) else ""
        if t.count("(") > t.count(")") and nxt:
            out.append(tidy_form(t + nxt))
            i += 2
            continue
        if t.endswith("(e)") and nxt == "ing":
            out.append(tidy_form(t + "ing"))
            i += 2
            continue
        cleaned = tidy_form(t)
        if cleaned:
            out.append(cleaned)
        i += 1
    return [x for x in out if x]


def wrap_ipa(ipa: str) -> str:
    ipa = (ipa or "").strip()
    if not ipa:
        return ""
    if ipa.startswith("/") or ipa.startswith("["):
        return ipa
    return f"/{ipa}/"


def pick_ipa(sounds: list) -> str:
    if not sounds:
        return ""
    ipas = []
    for s in sounds:
        ipa = (s.get("ipa") or "").strip()
        if not ipa:
            continue
        tags = " ".join((s.get("tags") or []) + (s.get("raw_tags") or []))
        ipas.append((tags, ipa))
    if not ipas:
        return ""
    for want in ("General-American", "Received-Pronunciation", "General American", "US", "UK", "American", "British"):
        for tags, ipa in ipas:
            if want.lower() in tags.lower() or want in tags:
                return wrap_ipa(ipa)
    for tags, ipa in ipas:
        tl = tags.lower()
        if "sinological" not in tl and "pinyin" not in tl:
            return wrap_ipa(ipa)
    return wrap_ipa(ipas[0][1])


def sense_score(pos: str, gloss: str) -> int:
    pos = (pos or "").lower()
    score = 0
    if pos in LOW_POS:
        score -= 20
    if any(x in (gloss or "") for x in LOW_GLOSS):
        score -= 15
    if pos in {"noun", "verb", "adj", "adv", "article", "prep", "conj", "pron", "名词", "动词", "形容词", "副词", "介词", "连词", "代词", "冠词"}:
        score += 6
    return score


def short_pos(pos: str) -> str:
    pos = (pos or "").strip()
    return POS_MAP.get(pos, POS_MAP.get(pos.lower(), ""))


def format_def(senses: list[dict], limit=4) -> str:
    ranked = sorted(senses, key=lambda s: -sense_score(s.get("pos") or "", s.get("gloss") or ""))
    parts, seen = [], set()
    for s in ranked:
        if sense_score(s.get("pos") or "", s.get("gloss") or "") < -10 and parts:
            continue
        gloss = (s.get("gloss") or "").strip()
        if not gloss or (gloss.startswith("参见") and len(gloss) < 8):
            continue
        piece = f"{short_pos(s.get('pos') or '')} {gloss}".strip()
        if piece not in seen:
            seen.add(piece)
            parts.append(piece)
        if len(parts) >= limit:
            break
    return "；".join(parts)


def simp_gloss(text: str) -> str:
    text = CC.convert(re.sub(r"\s+", " ", (text or "").strip()))
    if len(text) > 60:
        text = text[:59] + "…"
    return text


def chinese_from_translation(t: dict) -> str:
    code = (t.get("code") or t.get("lang_code") or "")
    lang = t.get("lang") or ""
    if code not in ("zh", "cmn", "zh-Hans", "zh-Hant", "yue") and "Chinese" not in lang and "Mandarin" not in lang:
        return ""
    # prefer Mandarin / zh over Cantonese when scoring later
    word = (t.get("word") or "").strip()
    if not word:
        return ""
    if "/" in word:
        # "醫院 /医院"
        parts = [p.strip() for p in word.split("/") if p.strip()]
        word = parts[-1] if parts else word
    return simp_gloss(word)


def collect_zh(needed: set[str]) -> dict:
    found: dict = {}
    with gzip.open(WIKT_ZH, "rt", encoding="utf-8") as f:
        for line in f:
            if not line.strip():
                continue
            try:
                o = json.loads(line)
            except Exception:
                continue
            if o.get("lang_code") != "en":
                continue
            key = (o.get("word") or "").strip().lower()
            if key not in needed:
                continue
            entry = found.setdefault(key, {"ipa": "", "senses": [], "form": o.get("word")})
            if not entry["ipa"]:
                entry["ipa"] = pick_ipa(o.get("sounds") or [])
            pos = o.get("pos_title") or o.get("pos") or ""
            for sense in o.get("senses") or []:
                glosses = [g for g in (sense.get("glosses") or []) if isinstance(g, str) and g.strip()]
                if not glosses:
                    continue
                kept = [simp_gloss(g) for g in glosses[:2]]
                kept = [g for g in kept if g]
                if kept:
                    entry["senses"].append({"pos": simp_gloss(pos), "gloss": "，".join(kept), "src": "zh"})
    return found


def iter_translations(o: dict):
    for t in o.get("translations") or []:
        yield t
    for sense in o.get("senses") or []:
        for t in sense.get("translations") or []:
            yield t


def collect_en(needed: set[str]) -> dict:
    found: dict = {}
    with gzip.open(WIKT_EN, "rt", encoding="utf-8") as f:
        for line in f:
            if not line.strip():
                continue
            try:
                o = json.loads(line)
            except Exception:
                continue
            if o.get("lang_code") and o.get("lang_code") != "en":
                continue
            key = (o.get("word") or "").strip().lower()
            if key not in needed:
                continue
            entry = found.setdefault(key, {"ipa": "", "senses": [], "form": o.get("word")})
            if not entry["ipa"]:
                entry["ipa"] = pick_ipa(o.get("sounds") or [])
            pos = o.get("pos") or ""
            # Prefer cmn/zh translations; keep yue only if later needed
            seen_local = set()
            for t in iter_translations(o):
                code = (t.get("code") or t.get("lang_code") or "")
                word = chinese_from_translation(t)
                if not word:
                    continue
                prefer = 1 if code in ("zh", "cmn", "zh-Hans", "zh-Hant") or "Mandarin" in (t.get("lang") or "") else 0
                if prefer == 0 and any(s.get("src") == "en-cmn" for s in entry["senses"]):
                    continue
                item = (pos, word)
                if item in seen_local:
                    continue
                seen_local.add(item)
                entry["senses"].append({"pos": pos, "gloss": word, "src": "en-cmn" if prefer else "en-other"})
    return found


def collect_cedict(needed: set[str]) -> dict[str, list[str]]:
    """Map English lemma -> unique Simplified Chinese heads, exact gloss match only."""
    index: dict[str, list[str]] = {k: [] for k in needed}
    line_re = re.compile(r"^(\S+)\s+(\S+)\s+\[[^\]]*\]\s+/(.+)/$")
    with gzip.open(CEDICT, "rt", encoding="utf-8") as f:
        for line in f:
            if not line or line.startswith("#"):
                continue
            m = line_re.match(line.strip())
            if not m:
                continue
            simp = m.group(2)
            defs = m.group(3).split("/")
            for d in defs:
                d0 = d.strip()
                if not d0 or d0.startswith("see ") or d0.startswith("variant of"):
                    continue
                core = re.sub(r"\([^)]*\)", "", d0).strip().lower()
                core = re.sub(r"^(to|a|an|the)\s+", "", core).strip(" .,;")
                if core in index:
                    if simp not in index[core]:
                        index[core].append(simp)
    return {k: v for k, v in index.items() if v}


def resolve(form: str, zh: dict, en: dict, cedict: dict) -> tuple[str, str, list[str], str]:
    keys = lookup_keys(form)
    senses: list[dict] = []
    ipa = ""
    srcs = set()
    for k in keys:
        if k in zh:
            srcs.add("zh.wiktionary")
            if not ipa:
                ipa = zh[k].get("ipa") or ""
            senses.extend(zh[k].get("senses") or [])
        if k in en:
            srcs.add("en.wiktionary")
            if not ipa:
                ipa = en[k].get("ipa") or ""
            # only add en Chinese translations; English glosses are not used
            senses.extend(en[k].get("senses") or [])
    definition = format_def(senses)
    if not definition:
        for k in keys:
            if k in cedict:
                srcs.add("CC-CEDICT")
                definition = "；".join(cedict[k][:4])
                break
    return ipa, definition, keys, "+".join(sorted(srcs))


def load_rows() -> list[dict]:
    data = json.loads(RAW.read_text(encoding="utf-8"))
    rows = []
    for r in data["rows"]:
        head = tidy_form(r["headword"])
        derivs = merge_split_tokens(r.get("derivatives") or [])
        if not head:
            continue
        rows.append({"cet6": bool(r.get("cet6")), "headword": head, "derivatives": derivs})
    if not any(r["headword"].lower() == "zoom" for r in rows):
        rows.append({"cet6": True, "headword": "zoom", "derivatives": []})
    return rows


def main():
    rows = load_rows()
    heads = [r["headword"] for r in rows]
    deriv_tokens = [d for r in rows for d in r["derivatives"]]
    print("headword rows", len(rows), "unique heads", len(set(h.lower() for h in heads)))
    print("cet6 heads", sum(1 for r in rows if r["cet6"]), "cet4 heads", sum(1 for r in rows if not r["cet6"]))
    print("derivatives", len(deriv_tokens), "unique", len(set(d.lower() for d in deriv_tokens)))

    prelim_keys = set()
    for r in rows:
        for form in [r["headword"], *r["derivatives"]]:
            prelim_keys.update(lookup_keys(form))
    print("lookup keys", len(prelim_keys))

    print("scanning zh.wiktionary...")
    zh = collect_zh(prelim_keys)
    print("  zh keys", len(zh))
    print("scanning en.wiktionary...")
    en = collect_en(prelim_keys)
    print("  en keys", len(en), "with zh trans", sum(1 for v in en.values() if v.get("senses")))
    print("indexing CC-CEDICT...")
    cedict = collect_cedict(prelim_keys)
    print("  cedict exact keys", len(cedict))

    attested = set(zh) | set(en)
    for r in rows:
        r["headword"] = expand_slash_display(r["headword"], attested)
        r["derivatives"] = [expand_slash_display(d, attested) for d in r["derivatives"]]

    store: dict[str, dict] = {}

    def add_form(form: str, is_deriv: bool, cet6: bool, parent: str = ""):
        key = form.lower()
        rec = store.get(key)
        if rec is None:
            store[key] = {
                "word": form,
                "cet6": cet6 and not (False),
                "is_derivative": is_deriv,
                "parent": parent if is_deriv else "",
                "from_cet4": not cet6,
                "from_cet6": cet6,
            }
        else:
            rec["from_cet4"] = rec["from_cet4"] or (not cet6)
            rec["from_cet6"] = rec["from_cet6"] or cet6
            if not is_deriv:
                rec["is_derivative"] = False
                rec["parent"] = ""
                rec["word"] = form
        rec = store[key]
        rec["cet6"] = rec["from_cet6"] and not rec["from_cet4"]

    for r in rows:
        add_form(r["headword"], False, r["cet6"])
        for d in r["derivatives"]:
            add_form(d, True, r["cet6"], r["headword"])

    with_def = with_ipa = 0
    words = []
    for rec in store.values():
        ipa, definition, aliases, src = resolve(rec["word"], zh, en, cedict)
        rec["ipa"] = ipa
        rec["definition"] = definition
        rec["aliases"] = aliases
        rec["source"] = src
        if definition:
            with_def += 1
        if ipa:
            with_ipa += 1
        words.append(rec)
    words.sort(key=lambda w: (w["word"].lower(), w["word"]))
    print(f"unique study forms {len(words)}; def {with_def}/{len(words)} ipa {with_ipa}/{len(words)}")

    cet4 = [w for w in words if w["from_cet4"]]
    cet6 = words
    meta = {
        "word_forms_source": "《全国大学英语四、六级考试大纲（2016年修订版）》词表",
        "definition_source": "中文维基词典、英语维基词典中文译义（经 Kaikki.org 提取）；缺释义时用 CC-CEDICT 补",
        "license": "词形来自上述考试大纲；释义与音标来自维基词典及 CC-CEDICT，均按 CC BY-SA 4.0 许可使用",
        "official_headwords_stated": 5418,
        "official_derivatives_stated": 2551,
        "extracted_headword_rows": len(rows),
        "extracted_unique_forms": len(words),
        "cet4_count": len(cet4),
        "cet6_book_count": len(cet6),
        "with_definition": with_def,
        "with_ipa": with_ipa,
        "note": "大纲正文每页42个词目，128页加末页 zoom 共5377条词目行（含同形异义词分行）。与大纲封面统计5418/2551略有出入；已去掉页脚误入的“词”字，并合并被拆开的词形。同形异义词合并为一条学习卡片。",
    }
    (OUT_DIR / "wordbook-meta.json").write_text(json.dumps(meta, ensure_ascii=False, indent=2), encoding="utf-8")
    for book_id, title, payload in (("cet4", "英语四级", cet4), ("cet6", "英语六级", cet6)):
        path = OUT_DIR / f"{book_id}.json"
        path.write_text(json.dumps({"meta": meta, "book_id": book_id, "title": title, "words": payload}, ensure_ascii=False), encoding="utf-8")
        print("wrote", path, "words", len(payload), "bytes", path.stat().st_size)

    for want in ("abandon", "hospital", "zoom", "center/centre", "x-ray", "o'clock", "analyze/analyse", "able", "a/an"):
        hits = [w for w in words if w["word"].lower() == want.lower() or w["word"].lower().startswith(want.split("/")[0].lower())]
        if hits:
            h = hits[0]
            print("SAMPLE", h["word"], "ipa=", h["ipa"], "src=", h["source"], "def=", (h["definition"] or "")[:80])
        else:
            print("SAMPLE missing", want)


if __name__ == "__main__":
    main()
