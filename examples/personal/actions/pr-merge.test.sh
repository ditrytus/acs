#!/bin/sh
# Tests of the merge actions and of the merge-behind probe, with a fake gh and
# a fake acs. Run: sh pr-merge.test.sh
set -u
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fail=0

mkdir "$tmp/bin"
cat > "$tmp/bin/gh" <<'GH'
#!/bin/sh
echo "$*" >>"$CALLS"
case "$1 $2" in
"pr view")
  [ -z "${UNREADABLE+x}" ] || { printf '%s' "$UNREADABLE"; exit 0; }
  printf '{"state":"%s","mergeable":"MERGEABLE","mergeStateStatus":"%s","isDraft":%s,"baseRefName":"main","autoMergeRequest":%s}\n' "${STATE:-OPEN}" "${MERGE_STATE:-BLOCKED}" "${DRAFT:-false}" "${AUTO:-null}" ;;
"repo view") printf '{"defaultBranchRef":{"name":"main"},"rebaseMergeAllowed":%s,"viewerDefaultMergeMethod":"%s"}\n' "${REBASE:-true}" "${METHOD:-SQUASH}" ;;
"pr update-branch") [ -z "${FAIL_UPDATE:-}" ] || { echo "no update" >&2; exit 1; } ;;
"pr merge") [ -z "${FAIL_MERGE:-}" ] || { echo "no auto-merge here" >&2; exit 1; } ;;
"pr ready") ;;
"api repos/o/r") echo "${ALLOWED:-true}" ;;
*) echo "unexpected gh call: $*" >&2; exit 1 ;;
esac
GH
cat > "$tmp/bin/acs" <<'ACS'
#!/bin/sh
case "$1" in
edit)
  # acs refuses an edit that changes nothing.
  [ "$3 ${4:-}" != "--label merge-updates=${ACS_LABEL_MERGE_UPDATES:-}" ] || { echo "acs edit: the edit changes nothing" >&2; exit 1; }
  echo "edit $3 ${4:-}" >>"$CALLS" ;;
*) echo "$1" >>"$CALLS" ;;
esac
ACS
chmod +x "$tmp/bin/gh" "$tmp/bin/acs"
export PATH="$tmp/bin:$PATH" CALLS="$tmp/calls" ACS_TASK=T-1
export ACS_LINK_PR=https://github.com/o/r/pull/7
unset ACS_LABEL_MERGE_UPDATES

# run runs a script with the variables given before its name.
run() { # script [VAR=value ...]
  script=$1; shift
  : >"$CALLS"
  out=$(env "$@" sh "$here/$script" 2>&1); got=$?
  # the calls that change the PR or the board
  did=$(grep -v -e '^pr view' -e '^repo view' -e '^api ' "$CALLS" | tr '\n' ';')
}
expect() { # name want-exit want-calls
  if [ "$got" != "$2" ]; then echo "FAIL $1: exit $got, want $2: $out"; fail=1
  elif [ "$did" != "$3" ]; then echo "FAIL $1: did '$did', want '$3'"; fail=1
  else echo "ok   $1"; fi
}
pr=$ACS_LINK_PR
on="edit --label merge-updates=7:1"

run pr-merge-when-green.sh
expect "merge updates by rebase, then turns on auto-merge" 0 "pr update-branch $pr --rebase;$on;pr merge $pr --auto --squash;"
run pr-merge-when-green.sh REBASE=false METHOD=MERGE
expect "a repository with no rebase gets a merge of the base" 0 "pr update-branch $pr;$on;pr merge $pr --auto --merge;"
run pr-merge-when-green.sh DRAFT=true METHOD=REBASE
expect "a draft is marked ready before auto-merge" 0 "pr update-branch $pr --rebase;pr ready $pr;$on;pr merge $pr --auto --rebase;"
run pr-merge-when-green.sh ACS_LINK_PR=
expect "a task with no PR is refused" 1 ""
run pr-merge-when-green.sh STATE=CLOSED
expect "a closed PR is refused" 1 ""
run pr-merge-when-green.sh FAIL_MERGE=1
expect "a refused auto-merge takes the label back" 1 "pr update-branch $pr --rebase;$on;pr merge $pr --auto --squash;edit --unlabel merge-updates;"

run pr-merge-when-green.sh DRAFT=true FAIL_UPDATE=1
expect "a draft whose update fails stays a draft" 1 "pr update-branch $pr --rebase;"

run pr-merge-when-green.sh ACS_LABEL_MERGE_UPDATES=7:1
expect "a second merge goes through" 0 "pr update-branch $pr --rebase;pr merge $pr --auto --squash;"
run pr-merge-when-green.sh ACS_LABEL_MERGE_UPDATES=6:1
expect "a merge takes over the label of another PR" 0 "pr update-branch $pr --rebase;$on;pr merge $pr --auto --squash;"
run pr-merge-when-green.sh DRAFT=true ALLOWED=false
expect "a repository with no auto-merge is refused before a change" 1 ""
run pr-merge-when-green.sh DRAFT=true FAIL_MERGE=1
expect "a refused auto-merge makes the PR a draft again" 1 "pr update-branch $pr --rebase;pr ready $pr;$on;pr merge $pr --auto --squash;edit --unlabel merge-updates;pr ready $pr --undo;"
run pr-merge-again.sh ACS_LABEL_MERGE_UPDATES=6:1
expect "the label of another PR updates nothing" 0 ""
run ../triggers/github-merge-behind.sh MERGE_STATE=BEHIND ACS_LABEL_MERGE_UPDATES=6:1
expect "the probe ignores the label of another PR" 1 ""

run pr-merge-again.sh ACS_LABEL_MERGE_UPDATES=7:2
expect "the third update runs" 0 "edit --label merge-updates=7:3;pr update-branch $pr --rebase;"
run pr-merge-again.sh ACS_LABEL_MERGE_UPDATES=7:3
expect "after three updates the board asks and updates no more" 0 "assume;edit --unlabel merge-updates;"
run pr-merge-again.sh ACS_LABEL_MERGE_UPDATES=7:1 FAIL_UPDATE=1
expect "an update that fails still counts" 1 "edit --label merge-updates=7:2;pr update-branch $pr --rebase;"

run pr-merge-cancel.sh AUTO='{}' ACS_LABEL_MERGE_UPDATES=7:1
expect "cancel turns auto-merge off" 0 "pr merge $pr --disable-auto;edit --unlabel merge-updates;"
run pr-merge-cancel.sh
expect "cancel with no auto-merge changes nothing" 0 ""
run pr-merge-cancel.sh STATE=MERGED AUTO='{}'
expect "cancel leaves a merged PR alone" 0 ""
run pr-merge-cancel.sh ACS_LINK_PR=
expect "cancel of a task with no PR passes" 0 ""
run pr-merge-cancel.sh AUTO='{}' FAIL_MERGE=1
expect "cancel that cannot turn auto-merge off refuses" 1 "pr merge $pr --disable-auto;"

run ../triggers/github-merge-behind.sh MERGE_STATE=BEHIND ACS_LABEL_MERGE_UPDATES=7:1
expect "the probe fires for a PR behind its base" 0 ""
run ../triggers/github-merge-behind.sh MERGE_STATE=BEHIND
expect "the probe ignores a task that nobody asked to merge" 1 ""
run ../triggers/github-merge-behind.sh ACS_LABEL_MERGE_UPDATES=7:1
expect "the probe ignores a PR that GitHub does not report behind" 1 ""

# An answer that a script cannot read is an error, never a "no".
for answer in 'not JSON' '' '{}'; do
  run pr-merge-when-green.sh UNREADABLE="$answer"
  expect "merge refuses the answer '$answer'" 1 ""
  run pr-merge-cancel.sh UNREADABLE="$answer" ACS_LABEL_MERGE_UPDATES=7:1
  expect "cancel refuses the answer '$answer'" 1 ""
  run ../triggers/github-merge-behind.sh UNREADABLE="$answer" ACS_LABEL_MERGE_UPDATES=7:1
  expect "the probe fails on the answer '$answer'" 2 ""
done

exit $fail
