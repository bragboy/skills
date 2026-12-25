---
name: move-session
description: Move the current Claude Code session to another project folder, so it can be resumed there with its full conversation. Checks the target, then puts one command on the clipboard for the user to run after exiting. Use on /move-session <folder>, or when the user asks to move, transfer or relocate this session to another directory.
---

Claude Code only. It stores each session under the folder it was started in, and `--resume` looks there. Moving a session means moving its history file, which must happen after the session has exited because it writes to that file until then. So you prepare the command and the user runs it. Never run the move yourself.

`move.sh` is next to this file. Below, `<skill-dir>` is the absolute path of this skill's folder.

## 1. Get the target

Take the folder from the arguments or the conversation. If there is none, ask. If it does not exist, ask before creating it: it may be a typo.

## 2. Check

```sh
<skill-dir>/move.sh --check "$CLAUDE_CODE_SESSION_ID" "<target>"
```

If it fails, tell the user why and stop. Do not work around it by moving files by hand. If `CLAUDE_CODE_SESSION_ID` is empty, ask the user for the id (`/status` shows it) instead of guessing from the newest file: another session may be writing too.

## 3. Build the command

One line, with real values filled in and paths quoted. Use the absolute `target:` path that the check printed:

```sh
WAIT_PID=<value of $CLAUDE_PID> "<skill-dir>/move.sh" <session-id> "<target>" && cd "<target>" && claude --resume <session-id>
```

- Leave out `WAIT_PID=...` if `CLAUDE_PID` is empty.
- Run `ps -o args= -p "$CLAUDE_PID"`. If the session was started with flags such as `--dangerously-skip-permissions` or `--model`, add the same ones to `claude --resume`. Leave out `--resume`, `--continue`, `--fork-session` and any prompt text.
- If `CLAUDE_CONFIG_DIR` is set, put it in front of both `move.sh` and `claude`.

Copy it with `pbcopy`, `wl-copy`, `xclip` or `xsel`, whichever exists. If the user may still need something you put on the clipboard earlier, say that it was replaced.

## 4. Tell the user

Keep it short:

1. Run `/exit`, then paste the command in the same terminal. Show the command too.
2. To reopen the session later: `cd "<target>" && claude --resume <session-id>`.
3. The old project's `CLAUDE.md`, memory and project settings stay behind. The new folder's load instead.

If background jobs or subagents are still running, say so first: exiting may stop them. The files the session worked on do not move, only the conversation.
