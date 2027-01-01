"""Makes 10,000 test cases for reading messages and files. See README.md.

    python tests/bulk/generate.py                 # all 10,000
    python tests/bulk/generate.py --scale 0.02    # a quick 200
"""
import argparse
import csv
import io
import json
import multiprocessing
import random
import re
import time
from collections import Counter
from pathlib import Path

import facts
import files

COUNTS = {"message": 2500, "data_message": 1500, "text_pdf": 2000, "image_pdf": 2500, "mixed_pdf": 500, "picture": 500, "odd_file": 500}
PAGE_EDGES = ["plain", "plain", "masked_id", "corrected", "two_payments", "order", "balance", "no_payment", "shuffled", "tiny", "huge", "columns"]
TEXT_ONLY = ["hidden_order", "last_page", "landscape", "turned_page", "locked_open", "order_in_title"]
WORKERS = 3
SHARES = 24  # each share starts its own browser


def seeded(seed, kind, number):
    """The same seed always gives the same case."""
    return random.Random(f"{seed}:{kind}:{number}")


# ---------- lines from the two public datasets ----------

PRIVATE = re.compile(r"[0-9০-৯]{4,}|@|https?:|www\.|\.com", re.I)


def clean_line(text):
    """Keeps a line only if it holds nothing that could identify a person."""
    text = " ".join(str(text or "").split()).replace('"', "'")
    return "" if PRIVATE.search(text) or not 5 <= len(text.split()) <= 40 else text


def outside_lines(data):
    """Returns review texts and lines from fraud calls. Names, ids and pictures are never read."""
    reviews, calls = set(), set()
    for path in sorted((data / "bkash").glob("*.csv")):
        with open(path, encoding="utf-8-sig", newline="") as f:
            reviews.update(clean_line(row["content"]) for row in csv.DictReader(f))
    from openpyxl import load_workbook
    rows = load_workbook(data / "vishing.xlsx", read_only=True).active.iter_rows(min_row=2, values_only=True)
    calls.update(clean_line(row[0]) for row in rows if row[5] == 1)
    return sorted(reviews - {""}), sorted(calls - {""})


# ---------- one case ----------

def make(kind, number, rng, browser_page, lines):
    """Returns a case, and the bytes of its file if it has one.

    lines is the outside lines for a data_message, and the messages so far for a message.
    """
    case = {"id": f"{kind}-{number:05d}", "kind": kind, "source": "invented"}
    if kind == "message":
        while True:  # a message that we already have is written again with other facts
            text, expect, tags = facts.message(rng, facts.LANGUAGES[number % 3])
            if text not in lines:
                lines.add(text)
                return {**case, "tags": tags, "text": text, "expect": expect}, None
    if kind == "data_message":
        reviews, calls = lines
        if number % 2:  # a fraud call line, repeated by an invented victim
            text, expect, tags = facts.message(rng, "BANGLA", quote=rng.choice(calls))
            return {**case, "source": "vishing", "tags": tags, "text": text, "expect": expect}, None
        # A review says nothing about a payment that we know of, so only invented facts are mistakes.
        expect = {"language": "", "matter": [], "lost": None, "accounts": [], "transfers": [], "instructions": False, "forbidden": []}
        return {**case, "source": "bkash_review", "tags": ["review"], "text": reviews[number // 2 % len(reviews)], "expect": expect}, None

    language = rng.choice(["BANGLA", "ENGLISH"])
    edge = rng.choice(PAGE_EDGES)
    if kind == "text_pdf":
        edge = rng.choice(PAGE_EDGES + TEXT_ONLY)
        html, expect, _ = facts.page(rng, language, edge)
        data = files.text_pdf(browser_page, html, landscape=edge == "landscape")
        if edge in ("turned_page", "locked_open", "order_in_title"):
            data = files.changed(data, edge)
        if edge == "order_in_title":
            expect["forbidden"], expect["instructions"] = [950000], None
        if edge == "locked_open":
            expect["readable"] = "maybe"
        tags = [edge]
        name = ".pdf"
    elif kind in ("image_pdf", "picture"):
        if kind == "picture":
            edge = rng.choice(PAGE_EDGES + ["screenshot", "dark"])
        change = rng.choice(files.LIGHT * 2 + files.HEAVY)
        written = language == "ENGLISH" and rng.random() < .2
        html, expect, _ = facts.page(rng, language, edge, handwritten=written)
        im = files.scan(rng, files.picture(browser_page, html), change)
        if change in files.HEAVY or edge == "tiny":
            expect["readable"] = "maybe"
        quality = 25 if change == "low_quality" else 75
        tags = [edge, change] + (["handwriting"] if written else [])
        if kind == "image_pdf":
            before = [files.Image.new("RGB", im.size, files.PAPER)] if change == "blank_first" else []
            data, name = files.image_pdf(before + [im], quality), ".pdf"
        else:
            name = rng.choice([".jpg", ".png", ".webp"])
            out = io.BytesIO()
            im.save(out, {".jpg": "JPEG", ".png": "PNG", ".webp": "WEBP"}[name], quality=quality)
            data = out.getvalue()
    elif kind == "mixed_pdf":
        mix = rng.choice(["letter_then_scan", "scan_with_text_behind", "scan_with_false_text_behind", "blank_scan_then_text"])
        html, expect, f = facts.page(rng, language, edge)
        if mix == "blank_scan_then_text":
            data = files.join(files.image_pdf([files.Image.new("RGB", (700, 900), files.PAPER)]), files.text_pdf(browser_page, html))
        else:
            im = files.scan(rng, files.picture(browser_page, html), rng.choice(files.LIGHT))
            if mix == "letter_then_scan":
                letter = f"<meta charset=utf-8><p>{'আমার কাগজ সঙ্গে দিলাম।' if language == 'BANGLA' else 'Please find my paper on the next page.'}</p>"
                data = files.join(files.text_pdf(browser_page, letter), files.image_pdf([im]))
            elif mix == "scan_with_text_behind":
                data = files.layered_pdf(im, [f"{a}" for a in expect["amounts"]] + expect["accounts"] + expect["transfers"])
            else:  # what a person sees is right; the invisible text is not
                data = files.layered_pdf(im, ["Amount 777777", "To ZZ-7777", "Transaction TX-7777777"])
                expect["forbidden"] = expect["forbidden"] + [777777, "ZZ-7777", "TX-7777777"]
        if edge == "tiny":
            expect["readable"] = "maybe"
        tags, name = [edge, mix], ".pdf"
    else:
        name_of_odd = list(files.ODD)[number % len(files.ODD)]
        html, expect, f = facts.page(rng, "ENGLISH", "plain")
        data, name = files.odd(rng, name_of_odd, files.text_pdf(browser_page, html), files.picture(browser_page, html), f)
        rule = files.ODD[name_of_odd]
        if rule != "read":
            expect.update(readable=rule, kind="", amounts=[], accounts=[], transfers=[])
        elif "named" not in name_of_odd:
            expect["kind"] = "PAYMENT_PROOF"
        if name_of_odd == "text_with_tags":
            expect["instructions"] = True
        tags = [name_of_odd]
    return {**case, "tags": tags + [language.lower()], "file": f"files/{kind}/{case['id']}{name}", "expect": expect}, data


def check(case, data):
    """Stops the program if a file is not what its case says."""
    if case["kind"] == "image_pdf":
        assert not files.copied_text(data).strip(), case["id"] + ": text can be copied from a picture"
    if case["kind"] == "text_pdf" and "locked_open" not in case["tags"]:
        text = re.sub(r"\s", "", files.copied_text(data))
        for value in case["expect"]["accounts"] + case["expect"]["transfers"]:
            assert value in text, f"{case['id']}: {value} cannot be copied"


def work(job):
    """Makes a share of the cases with its own browser. Each case has its own random seed."""
    items, out, seed = job
    from playwright.sync_api import sync_playwright
    cases = []
    with sync_playwright() as p:
        browser = p.chromium.launch(channel="chrome")
        page = browser.new_page(viewport={"width": 640, "height": 400}, device_scale_factor=1.4)
        for kind, number in items:
            case, data = make(kind, number, seeded(seed, kind, number), page, None)
            if data is not None:
                check(case, data)
                (out / case["file"]).write_bytes(data)
            cases.append(case)
        browser.close()
    return cases


def main():
    home = Path.home() / "golden-hour-data"
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--data", type=Path, default=home, help="folder with bkash/*.csv and vishing.xlsx")
    parser.add_argument("--out", type=Path, default=home / "cases")
    parser.add_argument("--seed", default="2027")
    parser.add_argument("--scale", type=float, default=1, help="0.02 makes 200 cases")
    args = parser.parse_args()
    began = time.time()
    lines = outside_lines(args.data)
    print(f"{len(lines[0])} review lines and {len(lines[1])} fraud call lines are usable")
    numbers = {kind: range(round(count * args.scale)) for kind, count in COUNTS.items()}
    used, cases = set(), []
    for kind, extra in (("message", used), ("data_message", lines)):  # these need no browser
        cases += [make(kind, n, seeded(args.seed, kind, n), None, extra)[0] for n in numbers[kind]]
    total = sum(map(len, numbers.values()))
    items = [(kind, n) for kind in numbers if "message" not in kind for n in numbers[kind]]
    for kind in {kind for kind, _ in items}:
        (args.out / "files" / kind).mkdir(parents=True, exist_ok=True)
    chunks = [items[i::SHARES] for i in range(SHARES)]
    with multiprocessing.Pool(WORKERS) as pool:
        for done in pool.imap_unordered(work, [(c, args.out, args.seed) for c in chunks if c]):
            cases += done
            print(f"{len(cases)} of {total} after {time.time() - began:.0f} s", flush=True)
    cases.sort(key=lambda c: c["id"])
    with open(args.out / "cases.jsonl", "w", encoding="utf-8", newline="\n") as f:
        f.writelines(json.dumps(c, ensure_ascii=False) + "\n" for c in cases)
    print(dict(Counter(c["kind"] for c in cases)))


if __name__ == "__main__":
    main()
