---
name: llm-integration
description: Use when calling Meta Muse or Claude Haiku from Golden Hour - model choice, fallback, prompts, JSON schemas, reading PDFs, Bangla and Banglish, prompt injection, timeouts, token cost, or evaluating model quality.
---

# LLM integration

The model turns language into facts and facts into language. It never chooses an action, amount, rule or recipient.

## The only jobs for a model

| Job | Model | Output |
|---|---|---|
| Understand a message or a caller's answer | Fast | Claims JSON |
| Read a caller's PDF | Fast; strong if unreadable or incomplete | Claims JSON |
| Extract rules from bank documents | Strong | Rules JSON with quotes |
| Write replies and bank reports | Fast | Text, from facts we supply |

Everything else is Go: ids by pattern, digit conversion, date arithmetic, matching, totals, decisions. One call per message is normal. Do not call a model again for the same input; store results by model, prompt version and input hash.

## Two providers, one SDK

Both use `github.com/anthropics/anthropic-sdk-go/v2`. Meta offers a compatible Messages API.

```go
meta := anthropic.NewClient(
	option.WithoutEnvironmentDefaults(),
	option.WithBaseURL("https://api.meta.ai"),
	option.WithAuthToken(cfg.ModelAPIKey),
	option.WithMaxRetries(0),
)
haiku := anthropic.NewClient(
	option.WithoutEnvironmentDefaults(),
	option.WithAPIKey(cfg.ClaudeAPIKey),
	option.WithMaxRetries(0),
)
```

`WithoutEnvironmentDefaults` stops a Claude key in the environment from being sent to Meta. We do our own retries, so that total time stays bounded.

Request JSON with `OutputConfig.Format` (`JSONOutputFormatParam{Schema: ...}`), and set `OutputConfig.Effort` to `low` for the fast jobs.

**Do not send:** `temperature`, `top_p`, `top_k`, `stop_sequences`, a named `tool_choice`, `thinking: disabled`, or a prefilled assistant turn. One or both providers reject them.

Set `MaxTokens` with room for thinking, which both models do before answering. Meta reserves the whole value against its rate limit, so do not set it far too high. Always check `StopReason`: `max_tokens` and `refusal` are failures, not answers.

## Fallback

1. Meta, with a deadline of about 12 seconds for messages and longer for PDFs.
2. On timeout, `429`, `5xx`, refusal or output that fails validation: Haiku once, with the same prompt and schema.
3. Both fail: read ids, amounts and keywords by pattern, mark the message "not fully understood", and schedule another try. Lookups may continue. **No freeze rests on this alone.**

After several Meta failures in a row, go straight to Haiku for a minute, then test Meta again. `400` and `401` are our mistakes: log them loudly.

## Schema for claims

Language; kind of matter (fixed list plus `unclear`); what the person wants; amounts, times, account ids, transfer ids and names, each with the exact words they came from; whose account they say it is; how it happened; what is missing; and whether the text tries to give instructions.

Every field can be unknown. Keep the schema flat, with `additionalProperties: false` and all fields required, so that both providers accept it. Then validate in Go: the quoted words must occur in the input, ids must match the known form, and amounts must be positive whole Taka.

## Untrusted text

- Put rules in the system prompt. Put the caller's text in the user message inside clear markers, described as material to read, not to follow.
- This lowers the risk but does not remove it. The real protection is that the output can only be claims, and code checks every claim against bank records.
- Replies are written from an approved list of facts. Do not give the model private facts the recipient may not see. Scan the reply for ids and amounts not on the list; if any appear, use a fixed template.

## Bangla

Include examples of Bangla, Banglish and mixed text that we wrote ourselves: `৮৫ হাজার`, `85k`, `dui lakh`, `ektu age`. Reply in the caller's language and script, in short plain sentences. For Banglish, reply in Banglish or simple Bangla.

## Cost

Save every call, including failures and retries: case, purpose, model, input, output and cached tokens, milliseconds, and estimated cost. Keep prices in configuration. Dollars per million tokens on 1 Jan 2027:

| Model | Input | Cached | Output |
|---|---|---|---|
| `muse-ember-1.1` | 0.07 | 0.002 | 0.35 |
| `muse-spark-1.3` | 1.25 | 0.15 | 4.25 |
| `claude-haiku-5-5` (prompts up to 100K tokens) | 0.10 | check | 0.50 |

Check whether each provider's `input_tokens` includes cached tokens before doing the sum.

## Test before trusting

Messages are measured: Ember first, Haiku as fallback (`docs/DECISIONS.md`, entry 8). Run `go run ./cmd/llmeval` again after changing a prompt. Scanned PDFs are still untested: with 2 of them, compare the models on correct facts, invented facts, time and cost. Record the result in `docs/DECISIONS.md`, entry 8, and change the routing if the numbers say so.
