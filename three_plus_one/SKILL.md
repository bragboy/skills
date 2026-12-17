---
name: three_plus_one
description: Review finished work 3+1 times before it becomes a pull request or is pushed. Three independent reviews from different angles (correctness, simplicity and design, safety and robustness), the lead triages and fixes what is real, then one more review aimed only at the fixes. Use on /three_plus_one, or when the user asks for a "3+1 review" or "3+1".
---

# 3+1 review

Run it at the end of a piece of work, after it is done and its checks pass, and before the pull request or push. The reasoning is in Braga J, "Why I Review My Work 3+1 Times" (blog.francium.tech): a single review is one roll of the dice; with independent reviews that each catch a share p of the mistakes, n reviews catch 1 - (1 - p)^n, and three is the knee of that curve. That only holds when the reviews are independent, so the three must look from different angles. Fixes are new code, so they get one more review of their own.

You are the **lead**. You keep the full context: what the work set out to do, what changed and why. The reviewers do not decide anything; you do.

## 1. Prepare

- Scale it to the work. For a trivial change (a typo, a one-line config, a rename) the full 3+1 is ceremony: do one quick pass yourself, say so, and move on.
- Make sure the work is finished and its own checks (tests, linters, type checks) pass. A 3+1 on half-done work is wasted.
- Pin down what is under review: usually the diff against the base branch (`git diff <base>...HEAD` plus uncommitted changes). Record the base commit so the +1 can diff the fixes alone.
- Write a short brief: the goal of the change in two or three sentences, the files involved, and any project rules that apply (CLAUDE.md, AGENTS.md, nested ones along the changed paths). Do not put your own opinion of the code in the brief; a reviewer handed your conclusion tends to confirm it.

## 2. Three reviews, in parallel, from different angles

Start three reviewer subagents at once, in one message, read-only (no edits, no commits). Each gets the same brief and the code, and one angle:

1. **Correctness.** Does it do what it claims? Logic errors, edge cases, off-by-ones, races, wrong assumptions about data, behaviour on empty, missing and unexpected input.
2. **Simplicity and design.** Look for a simpler way to get the same result: code that can go, a branch or abstraction that earns nothing, a helper or library that already does it, a shorter path through the logic. Also: consistent with the codebase and its conventions? Breaks a project rule? Are tests meaningful? Only propose a simplification when it is clearly simpler and keeps the behaviour; if the code is already as simple as it needs to be, say so. Do not invent one to have something to say.
3. **Safety and robustness.** Error handling, what happens when the network, a dependency or a step fails, security and privacy, permissions, data loss, backward compatibility with clients or data already out there.

Adapt the angles to the work when that makes them sharper (for UI work, accessibility and real-device behaviour can sit under robustness; for a migration, data safety), but keep three that do not overlap. Never run the same review three times: identical reviews share blind spots.

Ask each reviewer to read the surrounding code, not only the diff, and to return a list of findings, each with: file and line, what is wrong, a concrete failure scenario (inputs or state, and the wrong result), and severity (bug, risk, nit). Tell them a clean result is a good result: when they find nothing that matters, they say so in one line instead of padding the list with nits to look thorough. The three must not see each other's findings.

If you cannot start subagents, do the three passes yourself, one after another, each a fresh read with only that angle in mind, before you look at any fix.

## 3. Triage

Go through every finding yourself against the code:

- **Real and worth fixing:** keep it.
- **Not real** (misread code, already handled elsewhere, wrong assumption): reject it with a one-line reason.
- **Real but not worth fixing now** (out of scope, pre-existing, cosmetic, or the fix costs more than the problem): note it, do not fix.

Nothing has to be fixed just because a reviewer raised it. Accept a simplification only when the result is clearly simpler; a different style of the same complexity is not one.

Duplicates across reviewers count once; a finding two angles reached independently is a strong signal. Verify by reading or running code, not by trusting the reviewer's confidence.

## 4. Fix

Fix the accepted findings, yourself or through a subagent with a precise brief. Rerun the work's checks. Commit or stage the fixes separately from the work so their diff stands alone.

## 5. The +1: review the fixes

Start one more reviewer subagent on the fixes only: the diff from the state the three reviewed to now. Give it the brief and, for each fix, the finding it addresses. Its job:

- Does each fix actually solve its finding?
- Did a fix break anything next to it, or bring a new edge case, inconsistency or failure mode?

If the +1 finds a real problem, fix it and check that small fix yourself; only a fix that changes the design again needs another review. Do not loop endlessly. If there were no accepted findings, or the fixes were trivial enough to check by eye, there is nothing to +1: say so and skip it.

## 6. Report

End with a short summary for the user:

- the three angles and how many findings each raised,
- each accepted finding and its fix, and each rejected one with its reason,
- what the +1 said,
- anything left for later.

Then continue with what the user asked for next (open the PR, push, or hand back).
