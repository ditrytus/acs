#!/bin/sh
# gh_out runs gh and prints only its standard output, so that a hint that gh
# prints on its error stream does not get into the JSON that a script parses.
# When gh fails, gh_out also prints the error stream and returns gh's status,
# so that the caller's message gives the reason.
gh_out() {
  _gh_err=$(mktemp)
  if _gh_out=$(gh "$@" 2>"$_gh_err"); then
    rm -f "$_gh_err"
    printf '%s\n' "$_gh_out"
    return 0
  else
    _gh_status=$?
    [ -n "$_gh_out" ] && printf '%s\n' "$_gh_out"
    cat "$_gh_err"
    rm -f "$_gh_err"
    return $_gh_status
  fi
}
