# My Agent Skills

Skills I use with my coding agents, free for anyone to use. They follow the open `SKILL.md` format and are written to work with any agent that supports it. So far I use them with Claude Code and Codex.

## Install

Clone the repo and copy a skill folder into your agent's skills directory:

```sh
git clone https://github.com/bragboy/skills.git
cp -R skills/<skill-name> ~/.claude/skills/   # Claude Code
cp -R skills/<skill-name> ~/.codex/skills/    # Codex
```

Then invoke it by name, for example `/keep-brewing` in Claude Code.

## Skills

### Assume Reviewer

For long sessions. The agent becomes the lead: it plans the work, hands the heavy parts to subagents, reviews what they send back, and merges or commits it. This keeps the main conversation small, so it can run for a long time without losing track. Small jobs, like a one-line fix or a quick check, it just does itself. If the agent cannot spawn subagents, it does the work itself in small steps.

At the start it asks you how to work:

- **Landing Changes:** commit each accepted change, merge without committing, stage for you to commit, or ask each time.
- **Isolation:** a separate git worktree per subagent, or one shared working tree.
- **Parallelism:** one task at a time, or several at once when they are independent.
- **Review Depth:** skim the summary, read the diff, or read the diff and run the tests.

Each subagent keeps a small status file (`.agent-status/<task>.md`, kept out of git) with its own plan as numbered steps (it decides the steps and can change them as it goes), how long each finished step took, the step it is on now, an estimate of the time left (computed from its own step times, not guessed) and what it is waiting on. It deletes the file when it reports back. When you ask how an agent is doing, the lead answers from that file instead of interrupting it, for example "step 7 of 12, porting the scroll animations, running 6 min; about 25 min left". The file also shows when an agent is stuck: if it has not changed for a while and the process it says it is waiting on is gone, the lead nudges the agent once, then stops it and relaunches the rest of the work, and tells you why, instead of waiting forever.

It keeps a running list of what is done, in progress and next, and ends with a summary of what landed, what was rejected and what is left.

### Three Plus One

A 3+1 review of finished work before it becomes a pull request: three independent reviews, each from a different angle (correctness; simplicity and design; safety and robustness), then one more review aimed only at the fixes those three led to. The agent acts as the lead: it briefs the reviewers without its own opinion of the code, checks every finding against the code itself, fixes what is worth fixing, rejects the rest with a reason, and has the fixes reviewed once more. Reviewers are told a clean result is fine, so they do not pad findings, and trivial changes get one quick pass instead of the full ritual. The reasoning is in [Why I Review My Work 3+1 Times](https://blog.francium.tech/why-i-review-my-work-3-1-times-the-probability-behind-a-simple-habit-46748936b89b). Invoke it with `/three_plus_one`.

### Magic 3

Turns on Keep Brewing, Assume Reviewer and Three Plus One with one command, `/magic-3`, and asks no setup questions. Assume Reviewer runs with fixed settings: commit each accepted change, a separate git worktree per subagent, parallel when tasks are independent, and review by reading the diff and running the tests. Three Plus One runs once the work is finished, before any push or pull request. Needs the other three skills installed.

### Meeting Video to Doc

Turns a recorded meeting (an MP4 video plus its VTT transcript) into a dense Markdown document that another person or AI can work from. It is built for screen-share demos, where the speaker says "you can see here" or "type this" and the actual content is only on screen.

It reads the transcript first to find the moments that matter, then pulls just those frames from the video with `ffmpeg` instead of watching the whole thing. Commands and output seen on screen are retyped into code blocks, and only a few screenshots are kept, each labeled with its video timestamp.

Before writing, it shows you a map of the meeting's sections and asks:

- **Sections:** which parts of the meeting to cover.
- **Purpose:** runbook, decision log, design record, onboarding doc, or context for another AI.
- **On-Screen Content:** retype it as text, use screenshots, or both.
- **Screenshot Budget:** roughly how many images to include.

It never makes up what was on screen. Anything it could not read clearly is marked as unverified, and the document ends with a caveats section. Needs `ffmpeg` installed.

### Google Review Analysis

Reads the Google Maps reviews of a place and turns them into practical guidance for an actual visit, instead of a star average. It asks which place (a Maps link or name), the timeline (last year recommended, or 6 months, 2 years, all time, custom) and what you are going there for, and checks that a Google account is logged in before reading, since logged-out pages hide reviews.

It sorts by newest, scrolls through the whole window and expands every long review, then treats solicited reviews as noise: one-line five-stars, praise naming the same counter staff, bursts of similar reviews, single-review accounts. Detailed reviews of any rating carry the weight. The report covers the real rules and quirks: waiting, payment, hidden charges, what you can bring, parking and access, who may accompany whom, and whatever else your situation makes relevant, each with a confidence level and short dated quotes. It reads only and never posts anything. Invoke it with `/google-review-analysis`.

### Keep Brewing

Keeps shell jobs in the foreground for the rest of the session. The agent never starts a build, upload or test run in the background and then ends its turn. It runs commands directly, or waits on long jobs in chunks of a few minutes with a short progress update in between. Subagents are different: a running subagent already counts as work, so the agent starts them, ends its turn and comes back when they report, without watching them.

Why: some tools keep your computer awake only while an agent is working, such as the "until agents finish" mode of the caffeine cup in [Herdr](https://github.com/penso/herdr-gpui). A running subagent counts, but a background shell command does not: once the turn ends, nothing is working as far as the tool can tell, so your computer can go to sleep in the middle of the job. With this skill on, the computer stays awake exactly as long as the work runs, and no longer.

To stop a stuck job from keeping the computer awake forever, it waits at most 2 hours on any one job, then asks you whether to keep waiting or kill it.

### Compact Prep

For long sessions that are about to run out of context. When you invoke it, the agent gets the session ready for compaction, so nothing important is lost when the conversation is summarized.

It writes the current state to `.claude/handoff/` in your repo (kept out of git through `.git/info/exclude`):

- **`HANDOFF.md`:** rewritten each time, so it always shows the goal, what is done, what is next, key files and commands, gotchas, and loose ends like uncommitted changes or running jobs.
- **`decisions.md`:** an append-only log of decisions and the reasons for them, so earlier ones survive repeated handoffs.

Only lasting facts, like your preferences, corrections you gave it, and project constraints, go into the agent's memory. If the agent has no memory system, they go at the top of `HANDOFF.md` instead. If something is unclear, such as an open decision or uncommitted work, it first asks you up to 3-4 quick questions. It never commits, stashes or kills anything by itself.

At the end it copies a short continuation prompt to your clipboard and suggests a `/compact` command with a focus hint. Run the compaction, paste the prompt, and the agent picks up where it left off. You can run it as many times as you like in one session. It never tracks context size or nags you to run it.

### Change Bypass Color

Claude Code only. In bypass permissions mode, Claude Code shows a bright red "bypass permissions on" label under the prompt, and no setting, theme or mod can change just that label. This skill patches your own Claude Code binary so the label draws in a neutral gray (`#888`), or any short color you pass, such as `/change-bypass-color #999`.

It works on a copy first: a small Go program rewrites the label's color in the bundled source and makes Bun compile that one file from source instead of its precompiled bytecode. The script then re-signs the copy (on macOS), starts it in a hidden terminal to check that the label is no longer red and nothing failed to load, and only then swaps it in. The original binary is kept beside it as `<version>.orig`.

Every Claude Code update brings the red label back. Run the skill again, then `/restart`. If an update changes Claude Code's internals, it stops without installing anything and says where to look. Works on macOS (Apple Silicon or Intel) and Linux (x86-64). Needs Claude Code's native installer (`~/.local/bin/claude`), Go, and Perl. Run it from a folder Claude Code already trusts, or the check sees the trust prompt instead of the label.

### Move Session

Claude Code only. Moves the current session to another folder, for when a conversation started in one project turns out to belong somewhere else. Claude Code keeps each session under the folder it was started in, so you cannot simply resume it from another one.

Run `/move-session ~/some/folder`. The agent checks the target and copies one command to your clipboard. Exit the session, paste the command, and the conversation reopens in the new folder with its full history. The move has to wait until you exit because Claude Code writes to the history file until then, and the script refuses to run while the session is still open.

Only the conversation moves. The old project's files, `CLAUDE.md` and memory stay where they are, and the new folder's `CLAUDE.md` and memory load instead. Works on macOS and Linux.

### No Rm

Keeps long unattended runs from stalling on a delete prompt. Even in bypass permissions mode, Claude Code still asks before some deletions it considers risky, such as `rm -rf` or `rm` with wildcards. If you start a big job with lots of parallel agents and walk away, one such command can leave the whole run waiting for an approval nobody is there to give.

With this skill on, for the rest of the session, the agent never uses `rm` with wildcards, `rm -r` or `rm -rf`, or `rm` on paths outside the working directory. It also avoids workarounds that do the same thing, like `find -delete`, `xargs rm`, `git clean` or a script that deletes files. Instead it moves unwanted files to a `./.trash` folder in the working directory (kept out of git through `.git/info/exclude`), and you empty it when you are back. A single file can still be removed with a plain `rm` on one explicit path.

Subagents do not inherit the skill, so the agent copies the rules into every subagent's prompt. At the end of the session it tells you what is in `./.trash`.

This is an instruction, not a hard block. For a guarantee, pair it with a `PreToolUse` hook that rejects these commands, so the agent gets an immediate "no" instead of a prompt that waits.
