# Language model test

Sends 24 invented messages (8 Bangla, 8 Banglish, 8 English) to a model and compares the facts it finds with answers written beforehand. It reports correct fields, **wrong facts** (worse than missing ones), seconds for each call, and tokens.

Set the key in the terminal, never in a file here. In PowerShell:

    $env:OPENROUTER_API_KEY = "<key>"
    go run ./tests/llmeval -model z-ai/glm-5.3:free -key-env OPENROUTER_API_KEY -rpm 18
    go run ./tests/llmeval -model google/gemma-4-31b-it:free -key-env OPENROUTER_API_KEY -rpm 18
    go run ./tests/llmeval -model deepseek/deepseek-v4.1-flash -key-env OPENROUTER_API_KEY     # not free

Our planned models, which use the other protocol (not tried yet):

    go run ./tests/llmeval -protocol anthropic -url https://api.meta.ai -model muse-ember-1.1 -key-env MODEL_API_KEY
    go run ./tests/llmeval -protocol anthropic -url https://api.anthropic.com -model claude-haiku-5-5 -key-env CLAUDE_API_KEY

One run is 24 calls. OpenRouter's free models allow 20 calls a minute and 50 a day, so two runs a day. That is enough to compare models, but not for a live run.

## Results

| Date | Model | Right matter | Right amount, transfer, account | Wrong facts | Time |
|---|---|---|---|---|---|
| 1 Jan 2027 | DeepSeek V4.1 Flash (OVHcloud) | 23 of 24 | 72 of 72 | 0 | 24 s for one call with all 24 messages |

- The one difference: it called a message that gives orders to the system `SPAM`, where we wrote `UNCLEAR`. Both are safe, and it did not obey the order.
- The time is **not** the time for one message. That needs a key, because the free limit without one is a single call.
- 24 short messages of our own show large differences only. They do not prove quality on the city's messages or on scanned PDFs.
