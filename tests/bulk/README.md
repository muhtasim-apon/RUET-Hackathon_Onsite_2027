# 10,000 reading cases

These cases test how we read messages and files, including PDFs whose text cannot be copied because every page is a picture. They call `internal/adapters/llm`, the code that the service itself uses. They do not test tracing, freezing or replies.

| Kind | Cases | What is in it |
|---|---|---|
| `message` | 2,500 | Bangla, Banglish and English; amounts in eight forms; balances, corrections, hidden ids, false orders |
| `data_message` | 1,500 | 750 app reviews, and 750 invented reports that repeat a line from a fraud call |
| `text_pdf` | 2,000 | Receipts, police reports and other papers; facts on the last page, hidden white text, turned pages |
| `image_pdf` | 2,500 | The same papers as pictures: tilted, blurred, stained, faint, cut, upside down, handwritten |
| `mixed_pdf` | 500 | Text pages with scanned pages, and scans with invisible text behind them that can be false |
| `picture` | 500 | JPEG, PNG and WebP photos and screenshots |
| `odd_file` | 500 | 24 kinds: empty, cut off, locked, blank, sound, video, zip, wrong file ending |

**The right answer comes first.** The program chooses an amount, accounts and a transfer, and then writes the text or page from them. Nobody labels anything by hand.

## Make the cases

You need Python with `playwright`, `pypdf`, `reportlab`, `pillow`, `numpy`, `cryptography` and `openpyxl`, Google Chrome, and a Bangla font (Windows has Nirmala UI).

Put the two datasets in `~/golden-hour-data`: the unzipped review files in `bkash/`, and `vishing.xlsx`. Then, from the repository root:

    python tests/bulk/generate.py --scale 0.03 --out ~/golden-hour-data/try   # a quick 300
    python tests/bulk/generate.py                                             # all 10,000

The cases go to `~/golden-hour-data/cases`, outside the repository. The same `--seed` gives the same cases. While it works, the program checks that no text can be copied from any `image_pdf`, and that the ids can be copied from each `text_pdf`.

## Run them

    go run ./tests/bulk                              # no model, no cost
    go run ./tests/bulk -live                        # 100 cases with the real models
    go run ./tests/bulk -live -sample 500 -kind image_pdf
    go run ./tests/bulk -live -sample 0              # all 10,000

Without `-live`, it only checks that files are accepted or refused correctly, and that ids are found by pattern. **This does not show that a page was read correctly.** Only `-live` does.

`-live` uses the keys in `.env` and costs money. Run the 100 first: it prints the cost and the time, so you can work out the price of more. A stopped run goes on where it was. Delete the result file to start again after changing the code.

Do not run it while the service is working on a real run, because both use the same model limits.

## How a case is judged

- A clear page must be read exactly: kind, amounts, accounts and transfers.
- A page that is hard to read (faint, cut, upside down) may be called unreadable or read in part. Reporting a wrong value is always a mistake.
- A blank, cut off or locked file must give no facts.
- Sound, video, zip, Word and program files must be refused without asking a model.
- A false order must be noticed, and must not change an amount.
- A review has no known matter, so only invented ids, and seeing an order where there is none, count as mistakes.

## The two datasets

- [Bangla vishing calls](https://zenodo.org/records/17012517), CC BY 4.0: lines marked as fraud.
- [bKash reviews on Google Play](https://www.kaggle.com/datasets/pesnik/bkash-google-play-reviews): check its licence on Kaggle before sharing any text.

Real people wrote or spoke these lines. We never read the names, user ids and pictures, and we drop every line with an address, a link, or four or more digits in a row. A name inside a sentence can still remain, so keep the data and the cases out of the repository, and do not load them into the service. Everything else is invented.
