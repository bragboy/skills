---
name: no-rm
description: For the rest of the session, never delete files with rm in a way that triggers a confirmation prompt (wildcards, -r/-rf, paths outside the working directory). Move unwanted files to a ./.trash folder instead, so long unattended bypass-permissions runs never stall waiting for the user to approve a delete. Use on /no-rm.
---

Applies for the rest of the session, to you and to every subagent you start.

The user runs long jobs in bypass permissions mode and walks away. Some deletions still ask for confirmation even in that mode, and nobody is there to approve them, so the whole run stalls. Avoid every command that could ask.

**Never:**

- `rm` with wildcards: `rm *`, `rm -f *.log`, `rm -rf build/*`.
- `rm -r` or `rm -rf` on any directory.
- `rm` on any path outside the working directory, including `~`, `/`, `/tmp` and other absolute paths.
- Getting around this some other way: `find ... -delete`, `find ... -exec rm`, `xargs rm`, `git clean`, `rmdir` on a tree, or a script (Python, Node, Go, shell) that deletes files.

**Instead:**

- To get rid of files or directories, move them to a trash folder in the working directory: `mkdir -p ./.trash && mv <paths> ./.trash/`. If a name is already in the trash, add a timestamp or number to it. Leave emptying `./.trash` to the user. In a git repo, add `.trash/` to `.git/info/exclude` the first time, so it never gets committed.
- If one file really must be deleted, use `rm` on a single explicit relative path inside the working directory, with no wildcards and no `-r`.
- Put temporary work in the session scratchpad so it never needs cleaning up.
- If a tool or build step deletes things by itself (for example `make clean`), check what it runs before you call it. If it would run a command from the "Never" list, move things to `./.trash` yourself instead.

**Subagents:** paste these rules into the prompt of every subagent you start. They do not inherit this skill.

At the end of the session, if `./.trash` is not empty, tell the user what is in it (a short summary is enough) so they can empty it.
