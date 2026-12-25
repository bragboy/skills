#!/usr/bin/env bash
# Move a Claude Code session's history to another project folder.
#
#   move.sh --check <session-id> <target-dir>   validate only, change nothing
#   move.sh <session-id> <target-dir>           move it (exit the session first)
#
# Set WAIT_PID to the session's claude process to refuse while it still runs.
set -euo pipefail

die() { echo "move-session: $*" >&2; exit 1; }

check=
if [ "${1:-}" = --check ]; then check=1; shift; fi
[ $# -eq 2 ] || die "usage: move.sh [--check] <session-id> <target-dir>"

id=$1
[[ $id =~ ^[0-9a-fA-F-]{36}$ ]] || die "not a session id: $id"
[ -d "$2" ] || die "no such folder: $2"
target=$(realpath "$2")
projects=${CLAUDE_CONFIG_DIR:-$HOME/.claude}/projects

# Claude Code names a project's folder after its path, with every character
# other than a letter or digit turned into a dash.
name=$(perl -CSA -e '$_ = shift; s/[^a-zA-Z0-9]/-/g; print' "$target")
# Longer names get shortened with a hash, which this script does not reproduce.
[ ${#name} -le 200 ] || die "path too long: $target"
dest=$projects/$name

shopt -s nullglob
found=("$projects"/*/"$id".jsonl)
[ ${#found[@]} -gt 0 ] || die "session $id not found in $projects"
[ ${#found[@]} -eq 1 ] || die "session $id exists in several projects: ${found[*]}"
src=$(dirname "${found[0]}")

[ "$src" != "$dest" ] || die "session is already in $target"
[ ! -e "$dest/$id" ] || die "already exists: $dest/$id"

if [ -n "$check" ]; then
  printf 'id:     %s\nfrom:   %s\nto:     %s\ntarget: %s\n' "$id" "$src" "$dest" "$target"
  exit 0
fi

if [ -n "${WAIT_PID:-}" ] && kill -0 "$WAIT_PID" 2>/dev/null; then
  die "the session is still running (pid $WAIT_PID). Exit it with /exit first."
fi

mkdir -p "$dest"
# The folder holds subagent transcripts and saved tool output. Not every session has one.
if [ -d "$src/$id" ]; then mv "$src/$id" "$dest/"; fi
mv "$src/$id.jsonl" "$dest/"
echo "Moved session $id to $target"
