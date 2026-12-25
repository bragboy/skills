#!/bin/sh
# Patch the active Claude Code binary so "bypass permissions on" draws in a
# neutral color. Works on a copy, verifies it in a pseudo-terminal, and only
# then swaps it in, keeping the unpatched binary as <version>.orig.
# When the binary sits in an app bundle (macOS, 2.1.358+), the copy is a whole
# bundle in <bundle folder>.patched, and swapping it in means pointing the
# versions/<version> link at it. The original bundle is never modified.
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
case "$TARGET" in
  */*.app/Contents/MacOS/*)
    APP="${TARGET%/Contents/MacOS/*}"          # .../bundles/<id>/claude.app
    BUNDLE_DIR="$(dirname "$APP")"             # .../bundles/<id>
    PATCHED_DIR="${BUNDLE_DIR%.patched}.patched"
    STAGING="$PATCHED_DIR.tmp"
    IN_BUNDLE="${TARGET#"$BUNDLE_DIR"/}"       # claude.app/Contents/MacOS/claude
    CANDIDATE="$STAGING/$IN_BUNDLE"
    ;;
  *)
    APP=""
    CANDIDATE="$TARGET.patching"
    STAGING="$CANDIDATE"
    ;;
esac
trap 'rm -rf "$WORK" "$STAGING"' EXIT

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

if [ -n "$APP" ]; then
  # The last link on the way to the binary is the one to repoint at the end.
  VERSION_LINK=""
  NEXT="${CLAUDE_BIN:-$LINK}"
  while [ -L "$NEXT" ]; do
    VERSION_LINK="$NEXT"
    NEXT="$(readlink "$VERSION_LINK")"
    case "$NEXT" in /*) ;; *) NEXT="$(dirname "$VERSION_LINK")/$NEXT" ;; esac
  done
  rm -rf "$STAGING"
  mkdir -m 700 "$STAGING"
  cp -Rp "$APP" "$STAGING/"
else
  cp -p "$TARGET" "$CANDIDATE"
fi
"$WORK/patcher" -color "$COLOR" -like "$LIKE" "$CANDIDATE"
if [ "$OS" = Darwin ]; then
  # In a bundle, signing the app signs its binary and seals its Info.plist.
  SIGN="$CANDIDATE"
  [ -z "$APP" ] || SIGN="$STAGING/$(basename "$APP")"
  codesign --force -s - "$SIGN" 2>/dev/null
  codesign --verify --strict "$SIGN"
fi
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

if [ -n "$APP" ]; then
  rm -rf "$PATCHED_DIR"
  mv "$STAGING" "$PATCHED_DIR"
  if [ -z "$VERSION_LINK" ]; then
    echo "patched bundle: $PATCHED_DIR (no link led to the binary, so nothing was repointed)"
    exit 0
  fi
  ln -s "$PATCHED_DIR/$IN_BUNDLE" "$VERSION_LINK.new"
  mv -f "$VERSION_LINK.new" "$VERSION_LINK"
  echo "installed: $VERSION_LINK -> $PATCHED_DIR/$IN_BUNDLE"
  echo "unpatched bundle kept: ${BUNDLE_DIR%.patched}"
  echo "run /restart in each Claude session to pick it up"
  exit 0
fi

[ -e "$TARGET.orig" ] || cp -p "$TARGET" "$TARGET.orig"
mv "$CANDIDATE" "$TARGET"
echo "installed. backup: $TARGET.orig"
echo "run /restart in each Claude session to pick it up"
