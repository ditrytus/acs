#!/bin/sh
# gh_out runs gh and prints its standard output only. gh 2.106 prints a hint
# on its error stream when an agent runs it, and that text must not reach
# the JSON that a script parses. When gh fails, gh_out prints the error
# stream too and returns gh's status, so a caller's message still carries
# the reason, as it did with 2>&1.
gh_out() {
  _gh_err=$(mktemp)
  if _gh_out=$(gh "$@" 2>"$_gh_err"); then
    rm -f "$_gh_err"
    printf '%s\n' "$_gh_out"
    return 0
  else
    _gh_status=$?
    printf '%s\n' "$_gh_out"
    cat "$_gh_err"
    rm -f "$_gh_err"
    return $_gh_status
  fi
}
