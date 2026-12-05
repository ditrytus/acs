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
"pr view") printf '{"state":"%s","mergeable":"MERGEABLE","isDraft":%s,"baseRefName":"main","headRefName":"work","autoMergeRequest":%s}\n' "${STATE:-OPEN}" "${DRAFT:-false}" "${AUTO:-null}" ;;
"repo view") printf '{"defaultBranchRef":{"name":"main"},"rebaseMergeAllowed":%s,"viewerDefaultMergeMethod":"%s"}\n' "${REBASE:-true}" "${METHOD:-SQUASH}" ;;
"pr update-branch") [ -z "${FAIL_UPDATE:-}" ] || { echo "no update" >&2; exit 1; } ;;
"pr merge") [ -z "${FAIL_MERGE:-}" ] || { echo "no auto-merge here" >&2; exit 1; } ;;
"pr ready") ;;
"api "*) echo "${BEHIND:-0}" ;;
*) echo "unexpected gh call: $*" >&2; exit 1 ;;
esac
GH
cat > "$tmp/bin/acs" <<'ACS'
#!/bin/sh
case "$1" in
edit) echo "edit $3 ${4:-}" >>"$CALLS" ;;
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
on="edit --label merge-updates=1"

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

run pr-merge-again.sh ACS_LABEL_MERGE_UPDATES=2
expect "the third update runs" 0 "edit --label merge-updates=3;pr update-branch $pr --rebase;"
run pr-merge-again.sh ACS_LABEL_MERGE_UPDATES=3
expect "after three updates the board asks and updates no more" 0 "assume;edit --unlabel merge-updates;"
run pr-merge-again.sh ACS_LABEL_MERGE_UPDATES=1 FAIL_UPDATE=1
expect "an update that fails still counts" 1 "edit --label merge-updates=2;pr update-branch $pr --rebase;"

run pr-merge-cancel.sh AUTO='{}' ACS_LABEL_MERGE_UPDATES=1
expect "cancel turns auto-merge off" 0 "pr merge $pr --disable-auto;edit --unlabel merge-updates;"
run pr-merge-cancel.sh
expect "cancel with no auto-merge changes nothing" 0 ""
run pr-merge-cancel.sh STATE=MERGED AUTO='{}'
expect "cancel leaves a merged PR alone" 0 ""
run pr-merge-cancel.sh ACS_LINK_PR=
expect "cancel of a task with no PR passes" 0 ""
run pr-merge-cancel.sh AUTO='{}' FAIL_MERGE=1
expect "cancel that cannot turn auto-merge off refuses" 1 "pr merge $pr --disable-auto;"

run ../triggers/github-merge-behind.sh BEHIND=2 ACS_LABEL_MERGE_UPDATES=1
expect "the probe fires for a PR behind its base" 0 ""
run ../triggers/github-merge-behind.sh BEHIND=2
expect "the probe ignores a task that nobody asked to merge" 1 ""
run ../triggers/github-merge-behind.sh ACS_LABEL_MERGE_UPDATES=1
expect "the probe ignores a PR that is up to date" 1 ""

exit $fail
