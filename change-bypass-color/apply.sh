#!/bin/sh
# Patch the active Claude Code binary so "bypass permissions on" draws in a
# neutral color. Works on a copy, verifies it in a pseudo-terminal, and only
# then swaps it in, keeping the unpatched binary as <version>.orig.
# Works on macOS (Mach-O, re-signed ad hoc) and Linux (ELF, no signing).
#
# usage: apply.sh [mode|color]
#   2.1.339+ (Bun AOT builds): borrow the color of another mode: default (gray,
#   the default), plan, acceptEdits or auto.
#   Older builds: a theme key or #rgb that fits (default #888).
set -eu

ARG="${1:-}"
COLOR="#888"
LIKE="default"
case "$ARG" in
  "") ;;
  default|plan|acceptEdits|auto) LIKE="$ARG" ;;
  *) COLOR="$ARG" ;;
esac
SKILL_DIR="$(cd "$(dirname "$0")" && pwd)"
LINK="$HOME/.local/bin/claude"
TARGET="$(readlink -f "${CLAUDE_BIN:-$LINK}")"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/bypass-color.XXXXXX")"
CANDIDATE="$TARGET.patching"
trap 'rm -rf "$WORK" "$CANDIDATE"' EXIT

echo "claude binary: $TARGET ($("$TARGET" --version))"

OS="$(uname -s)"
# Go comes from mise. Over plain ssh, or with no global Go version set (as on
# the Ubuntu desktop), plain `go` is missing, so fall back to mise's go@1.27.
if go version >/dev/null 2>&1; then GO="go"; else GO="mise exec go@1.27 -- go"; fi
(cd "$SKILL_DIR/patcher" && $GO build -o "$WORK/patcher" .)

if "$WORK/patcher" -dry-run -color "$COLOR" -like "$LIKE" "$TARGET" | grep -q "already patched"; then
  echo "already patched; nothing to do"
  exit 0
fi

cp -p "$TARGET" "$CANDIDATE"
"$WORK/patcher" -color "$COLOR" -like "$LIKE" "$CANDIDATE"
[ "$OS" = Darwin ] && codesign --force -s - "$CANDIDATE" 2>/dev/null
"$CANDIDATE" --version >/dev/null

# Start the patched copy in bypass mode in a pseudo-terminal, from the current
# directory (the invoking Claude session's, so already trusted), and read the
# footer's color and any startup error.
OUT="$WORK/screen.txt"
# BSD script (macOS) takes the command as arguments; util-linux script (Linux)
# takes it as one -c string. COLORTERM makes the footer use 24-bit color
# codes, which the check below reads, even over ssh.
run_in_pty() {
  if [ "$OS" = Darwin ]; then
    TERM=xterm-256color COLORTERM=truecolor script -q -F "$OUT" "$CANDIDATE" --dangerously-skip-permissions
  else
    TERM=xterm-256color COLORTERM=truecolor script -q -f -c "$CANDIDATE --dangerously-skip-permissions" "$OUT"
  fi
}
((sleep 14; printf '\003') | run_in_pty >/dev/null 2>&1) &
RUNNER=$!
sleep 16
pkill -f "$CANDIDATE --dangerously-skip-permissions" 2>/dev/null || true
kill "$RUNNER" 2>/dev/null || true
wait "$RUNNER" 2>/dev/null || true

if LC_ALL=C grep -a -q -E 'SyntaxError|ReferenceError|TypeError' "$OUT"; then
  echo "patched copy fails to start; installed binary left unchanged:" >&2
  LC_ALL=C tr -c '[:print:]\n' '.' <"$OUT" | head -20 >&2
  exit 1
fi
# The last color set before the label, however far back: when the label has
# the same color as the line above it, the renderer does not repeat the code.
FOOTER="$(perl -0777 -ne 'print "$1\n" while /\e\[(38;[25];[0-9;]+)m(?:(?!\e\[38;).)*?bypass permissio/sg' "$OUT" | tail -1)"
if [ -z "$FOOTER" ]; then
  echo "could not see the bypass footer in the patched copy; installed binary left unchanged" >&2
  KEPT="${TMPDIR:-/tmp}/bypass-color-screen.txt"
  cp "$OUT" "$KEPT"
  echo "(a trust prompt or onboarding screen may have shown instead; screen capture: $KEPT)" >&2
  exit 1
fi
case "$FOOTER" in
  "38;2;255;107;128") echo "footer is still red: patch had no effect; installed binary left unchanged" >&2; exit 1 ;;
esac
echo "verified footer: $FOOTER"

[ -e "$TARGET.orig" ] || cp -p "$TARGET" "$TARGET.orig"
mv "$CANDIDATE" "$TARGET"
echo "installed. backup: $TARGET.orig"
echo "run /restart in each Claude session to pick it up"
