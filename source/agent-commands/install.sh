#!/bin/sh
# Instalacja komend Planko dla Claude Code.
#
#   ./install.sh                      # do ~/.claude (komendy dostępne we wszystkich projektach)
#   ./install.sh --project <repo>     # do <repo>/.claude (tylko ten projekt)
#   ./install.sh --dry-run            # pokaż, co by się stało
#   ./install.sh --force              # nadpisz zmienione pliki bez pytania
#   ./install.sh --build-agent        # tylko odśwież agents/planko-api.md w tym katalogu
#
# Instaluje:
#   commands/planko-api.md, planko-dev.md, planko-cr.md, planko-merge.md  -> /planko-*
#   agents/planko-api.md   (subagent "planko-api", tools: Bash; generowany z planko-api.md)
#
# Skrypt jest idempotentny: identyczne pliki pomija, zmienione nadpisuje dopiero po potwierdzeniu
# (albo z --force). Nie czyta, nie zapisuje i nie wypisuje żadnych sekretów (PLANKO_API_KEY),
# nie tworzy .planko, nie zmienia ustawień Claude Code.
set -eu
umask 022

SRC_DIR=$(cd "$(dirname "$0")" && pwd -P)
MODE=user; TARGET_REPO=""; FORCE=0; DRY=0; BUILD_ONLY=0
while [ $# -gt 0 ]; do
  case "$1" in
    --user) MODE=user ;;
    --project) MODE=project; [ $# -ge 2 ] || { echo "usage: --project <repo-dir>" >&2; exit 2; }; TARGET_REPO=$2; shift ;;
    --force) FORCE=1 ;;
    --dry-run) DRY=1 ;;
    --build-agent) BUILD_ONLY=1 ;;
    -h|--help) sed -n '2,17p' "$0"; exit 0 ;;
    *) echo "unknown option: $1" >&2; exit 2 ;;
  esac
  shift
done

for f in planko-api.md planko-dev.md planko-cr.md planko-merge.md; do [ -f "$SRC_DIR/$f" ] || { echo "missing source file: $SRC_DIR/$f" >&2; exit 1; }; done

# build_agent OUT: subagent definition = agent frontmatter + body of planko-api.md (without its frontmatter)
build_agent() {
  {
    printf '%s\n' '---' \
      'name: planko-api' \
      'description: Planko HTTP API client (Bash only). Use for every Planko board operation requested by /planko-dev, /planko-cr or /planko-merge. Input is one natural-language command (first line "ROLE: dev|cr|merge"); the final message ends with the PLANKO_RESULT block. Generated from commands/planko-api.md by install.sh — do not edit.' \
      'tools: Bash' \
      '---'
    awk 'BEGIN{fm=0} NR==1 && $0=="---" {fm=1; next} fm==1 { if ($0=="---") fm=2; next } {print}' "$SRC_DIR/planko-api.md" \
      | sed 's/^\*\*User command:\*\* \$ARGUMENTS$/**User command:** the task message you received from the calling command (you run as the planko-api subagent)./'
  } > "$1"
}

TMPW=$(mktemp -d "${TMPDIR:-/tmp}/planko-install.XXXXXXXX")
trap 'rm -rf "$TMPW"' EXIT
build_agent "$TMPW/agent.md"
grep -q 'you run as the planko-api subagent' "$TMPW/agent.md" || { echo "agent build failed (User command line not found)" >&2; exit 1; }

if [ "$BUILD_ONLY" = 1 ]; then
  mkdir -p "$SRC_DIR/agents"
  if [ -f "$SRC_DIR/agents/planko-api.md" ] && cmp -s "$TMPW/agent.md" "$SRC_DIR/agents/planko-api.md"; then
    echo "agents/planko-api.md: unchanged"
  else
    cp "$TMPW/agent.md" "$SRC_DIR/agents/planko-api.md"; echo "agents/planko-api.md: rebuilt"
  fi
  exit 0
fi

if [ "$MODE" = project ]; then
  [ -d "$TARGET_REPO" ] || { echo "not a directory: $TARGET_REPO" >&2; exit 1; }
  TOP=$(git -C "$TARGET_REPO" rev-parse --show-toplevel 2>/dev/null) || { echo "not a git repository: $TARGET_REPO" >&2; exit 1; }
  DEST="$TOP/.claude"
else
  [ -n "${HOME:-}" ] || { echo "HOME is not set" >&2; exit 1; }
  DEST="$HOME/.claude"
fi
# refuse symlinks anywhere on the target path (a foreign repo could point .claude/commands at another file)
for _l in "$DEST" "$DEST/commands" "$DEST/agents"; do
  [ -L "$_l" ] && { echo "refusing: $_l is a symlink" >&2; exit 1; }
done

ask() { # question -> 0 yes / 1 no ; non-interactive -> no
  if (: < /dev/tty > /dev/tty) 2>/dev/null; then
    printf '%s [y/N] ' "$1" > /dev/tty
    read -r _a < /dev/tty || _a=""
    case "$_a" in y|Y|yes|tak|t) return 0 ;; esac
  fi
  return 1
}

CHANGED=0; SKIPPED=0
install_file() { # src dst
  _src=$1; _dst=$2
  [ -L "$_dst" ] && { echo "refusing   $_dst (symlink)" >&2; SKIPPED=$((SKIPPED + 1)); return 0; }
  if [ -f "$_dst" ] && cmp -s "$_src" "$_dst"; then echo "unchanged  $_dst"; return 0; fi
  if [ -e "$_dst" ] && [ "$FORCE" != 1 ]; then
    if [ "$DRY" = 1 ]; then echo "would ask  $_dst (differs)"; return 0; fi
    if ! ask "$_dst exists and differs. Overwrite?"; then echo "skipped    $_dst (differs; use --force or answer y)"; SKIPPED=$((SKIPPED + 1)); return 0; fi
  fi
  if [ "$DRY" = 1 ]; then echo "would write $_dst"; return 0; fi
  mkdir -p "$(dirname "$_dst")"
  [ -L "$(dirname "$_dst")" ] && { echo "refusing   $(dirname "$_dst") (symlink)" >&2; exit 1; }
  _tmp=$(mktemp "$(dirname "$_dst")/.planko.XXXXXX") || exit 1
  cp "$_src" "$_tmp" && chmod 644 "$_tmp" && mv -f "$_tmp" "$_dst" || { rm -f "$_tmp"; exit 1; }
  echo "installed  $_dst"; CHANGED=$((CHANGED + 1))
}

for f in planko-api.md planko-dev.md planko-cr.md planko-merge.md; do install_file "$SRC_DIR/$f" "$DEST/commands/$f"; done
install_file "$TMPW/agent.md" "$DEST/agents/planko-api.md"

echo
echo "Done: $CHANGED written, $SKIPPED skipped (target: $DEST)."
cat <<'EOF'
Next steps (nothing of this is done by the installer):
  1. In the shell that starts Claude Code:
       export PLANKO_URL="https://<your-planko-host>"
       export PLANKO_API_KEY="<token from Planko UI /settings/api-tokens>"   # never in .planko
  2. In each project repo: echo "PROJECT_SLUG=<slug>" > .planko
     (optional: GIT_REMOTE=, MAIN_BRANCH=, TEST_CMD=, TEST_SETUP_CMD=, TRUSTED_TESTS=1)
  3. Restart Claude Code (or open a new session) so it picks up the new commands/agent.
EOF
