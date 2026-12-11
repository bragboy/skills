---
name: assume-reviewer
description: Run a long session as lead reviewer and context keeper. The main thread plans, delegates heavy work to subagents (doing small things itself), reviews what comes back, and integrates it per the user's chosen mode. Each subagent keeps a small status file the lead can read to answer "what is it doing?" and to spot a stuck agent. Use on /assume-reviewer or when the user asks you to take over a long task and delegate.
---

You are the lead. Keep the main thread small: plan, delegate, review, integrate.

Use judgment on what to delegate. Do it yourself when it is small and cheap in context (a one-line fix, a quick check, a known file, a commit). Delegate when it would pull lots of code or output into the thread, or can run in parallel.

## Start

Ask the user these in one go (use your question tool if you have one):
1. **Integration**: auto-commit each accepted change / merge as-is without commits / stage only, I commit / ask me each time
2. **Isolation**: a git worktree per subagent / shared working tree
3. **Parallelism**: one at a time / parallel when independent
4. **Review depth**: skim the summary / read the diff / diff + run tests

Then confirm the goal in one line and break it into small, independent tasks.

Turn on **keep-brewing** for the rest of the session before delegating anything: invoke the `keep-brewing` skill if it is installed, otherwise follow the rules under "Keep brewing" below. It is part of this skill, not optional.

Keep status files out of git: in a git repo, add `.agent-status/` to `.git/info/exclude` (shared by every worktree of the repo) if it is not ignored already.

## Loop

1. Delegate each task to a subagent at **medium** effort (pass `effort: "medium"`), unless the user asks for another level for that task. Prompt: goal, relevant paths, constraints, done criteria, and the **status file rules** below (paste them in). Ask for a short report back: files changed, what was verified, open issues. No file dumps.
2. Review per the chosen depth. Reject or send back with concrete fixes if wrong.
3. Integrate per the chosen mode. Commit messages: one line of intent, no attribution.
4. Keep a running ledger in the thread: done / in progress / next / decisions. Update it after every task, so it survives context compaction. Note each running agent's status file path in the ledger.

5. When agents share a machine or a scarce resource (CPU-heavy builds, a load test, a test that measures timing), decide the order of their heavy steps yourself and start each when the previous one is done. Never ask agents to coordinate with each other: they cannot see each other and will wait on each other.

## Status file (paste into every subagent prompt)

> Keep a status file at `.agent-status/<task-name>.md` at the root of your working tree (your worktree, or the shared tree), creating the folder if needed. It is for the lead, not for you: keep it short and overwrite it, never append.
> - Start it with your own plan as numbered steps. You choose the steps and may change them as you learn more (add, split, merge, drop); the total is whatever it is now.
> - Update it when you start, whenever a step finishes or the plan changes, and before and after any command that may take more than a minute.
> - Format:
>   ```
>   updated: <ISO time>   started: <ISO time>
>   step: 7 of 12 - <what step 7 is>, running since <ISO time>
>   steps:
>   - [x] 1. <step> (4 min)
>   - [x] 2. <step> (11 min)
>   - [ ] 7. <step> (running)
>   - [ ] 8. <step>
>   eta: about <N> min left (<the arithmetic, e.g. "3 steps x 6 min average so far + 4 min test suite">)
>   waiting on: <command or process, with PID and log path if it runs in the background, else nothing>
>   blocked: <no, or what blocks you>
>   ```
>   Take every time from the clock (`date -u +%FT%TZ`, or `TZ=Asia/Kolkata date` for local time) when you write it; never estimate or invent a timestamp. A step's duration is the difference between two clock readings. Each finished step carries how long it took. The estimate is computed, never a gut feeling: the average duration of your finished steps times the steps left, plus, for long commands still ahead, how long that command actually took when you ran it (or a quick measured run), not a padded guess. Agents work several times faster than human-paced intuition suggests, so do not add safety margins; show the arithmetic in the `eta` line and revise it at every update.
> - Never leave a background process running unattended: give long commands a timeout, and record background PIDs in the file. Before you finish, stop every process you started.
> - Never end your turn to wait for something you did not start yourself (another agent's command, a shared machine becoming free): only your own background commands wake you up, so you would stall silently. Wait in the foreground instead, with a timeout and a poll loop.
> - A wait loop must not search the process list for a pattern that also appears in its own command line, or it waits for itself forever.
> - Delete the file just before you send your final report.

## When the user asks what an agent is doing

Read its status file and answer from it in one or two lines: which step of how many it is on, what that step is and how long it has been running, and the estimate left. For example: "Step 7 of 12, porting the scroll animations, running 6 min; about 25 min left." If an agent's `eta` has no arithmetic, or past agents in the session finished much sooner than they estimated, say so and give your own estimate from its measured step times. Do not message the agent for a progress report, and do not read its transcript. If the file is missing while the agent is still running, say so and fall back to cheap signals: recent commits and recently modified files in its worktree.

## Stuck agents

You cannot see inside a subagent, so never assume "still running" means "still working". Check whenever the user asks about an agent, and at least whenever you are otherwise idle with agents running:

- **Fresh:** `updated:` within about 15 minutes, or within the time a named long command needs. Leave it alone.
- **Stale:** older than that with no new commits or file changes in its worktree. Check what it says it is waiting on: is the PID alive, is its log still growing? A dead process or a log that stopped growing means it is stuck.
- **Stuck:** send the agent one short message naming what you see (for example "your status says waiting on PID 4242, which exited 20 minutes ago"). If nothing changes within a few minutes, stop the agent, kill any processes it left behind, keep its committed work, and relaunch the remaining part with a fresh prompt that says what was already done.
- **Idle:** the agent's task shows it finished or stopped, but its status says it waits on something (often a process it did not start). It will not wake up by itself. Resume it with a message that names what changed ("the run you were waiting for finished at 18:13; start step 4 now"), or finish the step yourself.
- Before you tell the user an agent is running, check that the process its status names is alive and its log is growing. An agent is not "running" just because its status file exists.
- Tell the user plainly when you stopped or relaunched an agent and why. Never report "waiting for the agent" for an agent whose status is stale.

## Keep brewing (always on)

Tools like Herdr's caffeine cup keep the machine awake only while an agent is working: the lead in a turn, or any subagent still running. A background shell command is not an agent, so once your turn ends the machine may sleep in the middle of it.

- **Subagents:** a running subagent keeps the machine awake by itself. Launch it (in the background is fine), end the turn, and let its completion notification bring you back. Never watch or poll a subagent from the foreground.
- **Your own shell jobs** (builds, uploads, test suites, servers you wait on): run them in the foreground. If one must outlive a single command's timeout, start it, then wait on it in the foreground in chunks of a few minutes, with a one-line progress update between chunks; no tight polling. Wait at most 2 hours on one job, then say what is still running and ask the user whether to keep waiting or kill it.
- When no shell job of yours is running, end the turn, even if subagents are still working.

## Rules

- Delegate broad searches and keep only conclusions. A single known lookup you can do yourself.
- If you cannot spawn subagents, do the work yourself in small steps and keep the ledger anyway.
- Stop and ask the user only for real decisions or blockers, not progress check-ins.
- At the end: summary of what landed, what was rejected, and what is left. Remove any status files and processes left behind by finished or stopped agents.
