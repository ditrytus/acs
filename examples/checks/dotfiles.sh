#!/bin/bash
# Check for a repository with no make check: look only at the files that the
# branch changed against its base, each by kind. Run it in the worktree.
base_ref=${ACS_STACKED_ON_BRANCH:-}
if [ -n "$base_ref" ] && git rev-parse --verify -q "origin/$base_ref" >/dev/null; then
  base_ref=origin/$base_ref
fi
: "${base_ref:=origin/main}"
base=$(git merge-base "$base_ref" HEAD) || exit 1

count=0
fail() {
  echo "check failed: $1"
  exit 1
}

while IFS= read -r -d '' f; do
  [ -f "$f" ] || continue
  count=$((count + 1))
  case $f in
    *.sh)
      bash -n "$f" || fail "$f"
      if command -v shellcheck >/dev/null 2>&1; then
        shellcheck "$f" || fail "$f"
      fi
      ;;
    *.py)
      python3 -m py_compile "$f" || fail "$f"
      ;;
    *.json)
      python3 -m json.tool "$f" >/dev/null || fail "$f"
      ;;
    compose.yaml | */compose.yaml | docker-compose*.y*ml | */docker-compose*.y*ml)
      docker compose -f "$f" config -q || fail "$f"
      ;;
  esac
done < <(git diff -z --name-only --diff-filter=d "$base"...HEAD)
echo "checked $count files"
