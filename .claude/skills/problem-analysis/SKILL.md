---
name: problem-analysis
description: Use when working out what a Golden Hour problem really is before solving it - reading the problem statement again, analysing a Test Runner case or a wrong decision, finding hidden traps, assumptions, stakeholders or root causes, or explaining the problem to judges.
---

# Problem analysis

Understand first, then build. Judges give 15 marks for problem understanding and design, and ask "why this way?".

## The problem in one line

Each bank sees one piece of a theft and follows its own rules, while the money crosses all of them faster than people can talk. We supply the shared view, the speed and the proof.

## Who is affected

| Person | Needs | Harmed when we |
|---|---|---|
| Victim | Money stopped quickly, clear news | Are slow, or ask needless questions |
| Innocent account owner | Access to their own money | Freeze on suspicion alone |
| Bank officer | A reason they can defend | Hide doubts or cite the wrong rule |
| Each bank | Its rules followed, its customers' data kept private | Show one bank another's customers |
| Criminal | Time, and knowledge of how we trace | Explain our method in a refusal |

## Traps in the problem

| It looks like | It really is |
|---|---|
| A chatbot | Decisions about money, where text is only a clue |
| "Find fraud" | "How sure must we be before this particular action?" |
| Freeze as soon as possible | Freeze the right amount, under the right rule, **and make it permanent** |
| The person who is logged in can be trusted | Their identity is true; their story may not be |
| Money arrived there, so the owner is guilty | They may be a shop, an employee or another victim |
| The document says so | It may be replaced, irrelevant or changed tonight |
| The call failed | It may have worked |
| One message is one case | Several people may report one theft |
| The correct answer exists somewhere | The city never says. We must be able to defend ours |

## Method for any problem

Take about 10 minutes, and write the answers down.

1. **Restate** it in one or two plain sentences, without naming a solution.
2. **Separate** what we know (with its source), what we assume, and what we do not know.
3. **Who** gains or is harmed by each possible result?
4. **Limits:** time, rules, data we cannot see, conduct rules.
5. **Cause:** ask "why?" until the answer is something we can change. Check it against records, not memory.
6. **Options:** at least two, including "do nothing". For each: benefit, harm, cost, and what happens if we are wrong.
7. **Choose** the simplest option that meets the requirement. Say what would change our mind.
8. **Test:** name the observation that would prove us wrong, then look for it.

Put lasting choices in `docs/DECISIONS.md`, unknowns in `docs/RESEARCH.md`, and new cases in `docs/TEST_MATRIX.md`.

## Analysing a Test Runner case

Read only what the API and dashboard show. Draw the story on a time line:

1. What did the person say, and what do the records show? Where do they differ?
2. Where did the money go, minute by minute? When was the last moment a freeze could have worked?
3. Which rule applied, and what evidence did it need? When could we have had it?
4. Which accounts could belong to innocent people? What supports that?
5. What did we do at each moment, with what we knew **then**?

## When a decision was wrong

Find the first step that went wrong, not the last:

| First fault | Fix in |
|---|---|
| Misread the text | Prompt, schema or validation |
| Missed or overcounted money | Trace |
| Too sure or not sure enough | Signals and levels |
| Wrong or old rule | Policy choice or extraction |
| Right decision, too late | Order of work, parallel steps |
| Right decision, lost or repeated | Actions and restart |
| Right decision, poorly explained | Records |

Then ask, "What **general** rule would handle this and its opposite?" Write a test for both, using invented data. A fix that fits only this person, account or problem breaks the event rules.

## Done when

A teammate who did not take part can read the result and explain the problem, the cause, the choice and the remaining doubt.
