---
name: change-bypass-color
description: Re-apply the local patch that draws Claude Code's red "bypass permissions on" footer label in a neutral gray (or another color). Use when the user invokes /change-bypass-color, typically after Claude Code auto-updated and the label went red again, or asks to change that label's color.
---

# Change the bypass permissions label color

Claude Code draws "bypass permissions on" in the theme's `error` red. No
setting or mod can change just that label, so this skill patches the user's
own Claude Code binary. The user asked for this and accepts that every update
undoes it.

It works on the user's two machines: the Mac (Mach-O binary, re-signed ad hoc
with `codesign`) and the Ubuntu desktop (x86-64 ELF binary, no signing). Both
use the native install at `~/.local/bin/claude`. It needs Go (from mise; if no
global Go version is set, as on Ubuntu, the script runs `mise exec go@1.27`)
and `perl`.

There are two kinds of build, and the patcher picks the right path itself:

- **Source builds (up to 2.1.337, Bun 1.4.4)**: the JavaScript source is in
  the binary. The patcher rewrites `color:"error"` in the mode table and drops
  the module's bytecode so Bun compiles the patched source.
- **AOT builds (2.1.339 and later, Bun 1.4.6)**: Bun compiles the JavaScript
  to native code ahead of time (a `BUNAOT01` blob in the payload) and ships no
  source. The patcher finds the compiled mode table and changes which string
  ID the bypass entry loads for its color, so it borrows another mode's color.
  The format is reverse-engineered and documented at the top of
  `patcher/aot.go`. Only arm64 (the Mac) is supported: on an x86-64 AOT build
  (the Ubuntu desktop) the patcher stops with an error.

## Run it

```sh
sh ~/.claude/skills/change-bypass-color/apply.sh          # gray
sh ~/.claude/skills/change-bypass-color/apply.sh plan     # AOT builds: another mode's color
sh ~/.claude/skills/change-bypass-color/apply.sh '#999'   # source builds: another color
```

Run it in the foreground from the session's own directory (it is trusted, so the
test run skips the folder trust prompt); it takes about 40 seconds. It:

1. resolves the active binary from `~/.local/bin/claude`,
2. builds `patcher/` (Go) and exits early if that binary already has the color,
3. patches a copy beside it, re-signs it ad hoc (macOS only), and starts it in a pseudo-terminal in bypass mode to check the footer is no longer red and nothing failed to parse,
4. only then keeps the unpatched binary as `<version>.orig` and moves the copy over the original.

When it finishes, tell the user to run `/restart` in each Claude session. The
running process keeps the old binary until then.

`CLAUDE_BIN=/path/to/binary` patches another binary instead, for testing on a copy.

## Colors

The user also has a zsh function `bypass_color` that runs `apply.sh` from
`~/workspace/labs/throwaway` with the same arguments.

**AOT builds** can only borrow a color string the mode table already loads:
`default` (the default: `inactive`, gray, #999 in the dark theme), `plan`,
`acceptEdits` or `auto`. Arbitrary hex is not possible there. The `dontAsk`
mode changes too: the compiled code keeps bypass's color in a register that
the `dontAsk` entry reuses (both were `error`).

**Source builds**: a color must fit in the bytes of the old value: up to 5 characters over the
original `"error"`. That allows `#rgb` hex (`#888`, `#999`, `#aaa`) or a theme
key of up to 5 letters (`text`). `#rrggbb` does not fit, and the patcher refuses it.

## When it fails

The script never touches the installed binary unless the patched copy was
verified. Report its output, then:

- `bypass mode color not found in the compiled mode table`, `string ... not
  found in the AOT string table` or `AOT section table not found`: the AOT
  layout or the compiled mode table changed. Read the comment at the top of
  `patcher/aot.go`, then re-derive it: find the string pool section holding
  `bypass permissions`, its `(offset<<7)|len` entry in the string table (the
  entry index is the string ID), the `movz/movk` pair loading that ID in the
  code, and the color ID pair right after it. Disassemble with a `.long` file,
  `clang -c -arch arm64` and `objdump -d` (no llvm-mc here).
- `ahead-of-time compiled build on x86-64`: the Ubuntu desktop got an AOT
  build. Port the decoding in `patcher/aot.go` to x86-64 (IDs are likely
  loaded with `mov r32, imm32`).
- `bypass mode color not found`: source build whose mode table changed. Search the
  binary for `external:"bypassPermissions"` (`LC_ALL=C grep -a -b -o -F`) and
  update `colorRe` in `patcher/main.go`.
- `no __BUN,__bun section` or `no .bun section`: Bun moved its payload. Look
  for it with `otool -l` (macOS) or `readelf -S -W` (Linux).
- `Bun trailer not found` or `module table size ... not a multiple of 52`: Bun's
  executable layout changed (it was Bun 1.4.4). Recheck the trailer's 32-byte
  Offsets struct and the 13-word module record documented in `patcher/main.go`.
- `footer is still red`: on a source build, Bun ran bytecode anyway. Check how this Bun version
  decides to use a module's bytecode.
- `could not see the bypass footer`: the copy showed another screen first
  (trust prompt, onboarding, update notice). Read the capture and adjust the test.
  Run from a folder Claude already trusts: over plain ssh the shell starts in
  the home folder, which shows the trust prompt every time.

## Undo

```sh
V="$(readlink -f ~/.local/bin/claude)"; mv "$V.orig" "$V"
```

Then `/restart`.
