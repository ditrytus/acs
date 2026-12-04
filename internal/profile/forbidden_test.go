package profile

import (
	"strings"
	"testing"
)

const smallProfile = `profile: p
task_types: {task: w}
workflows:
  w:
    initial: new
    statuses:
      new: {category: todo, owner: human, needs: Do it.}
      done: {category: done, final: true}
    transitions:
      finish: {from: new, to: done, restrict: human}
`

func TestRootForbiddenCommands(t *testing.T) {
	t.Parallel()
	p, err := Parse([]byte(smallProfile))
	if err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]string{
		`pkill -f "^sleep 3600" -P 1`:                    "pkill",
		`killall node`:                                   "killall",
		`/usr/bin/pkill node`:                            "pkill",
		`\pkill node`:                                    "pkill",
		`"pkill" node`:                                   "pkill",
		`cd /tmp; pkill node`:                            "pkill",
		`true && pkill node`:                             "pkill",
		`false || pkill node`:                            "pkill",
		`echo x | pkill node`:                            "pkill",
		`echo "$(pkill node)"`:                           "pkill",
		"echo `pkill node`":                              "pkill",
		`echo x | xargs -n 1 pkill`:                      "pkill",
		`sudo -u root pkill node`:                        "pkill",
		`env -u HOME A=1 pkill node`:                     "pkill",
		`exec pkill node`:                                "pkill",
		`time pkill node`:                                "pkill",
		`nohup pkill node &`:                             "pkill",
		`timeout -s KILL 5 pkill node`:                   "pkill",
		`if true; then pkill node; fi`:                   "pkill",
		`(sleep 1; pkill node)`:                          "pkill",
		`bash -c "pkill node"`:                           "pkill",
		`zsh -lc 'cd /; pkill node'`:                     "pkill",
		`eval "pkill node"`:                              "pkill",
		"bash <<'EOF'\npkill node\nEOF":                  "pkill",
		"cat <<EOF\n$(pkill node)\nEOF":                  "pkill",
		"sleep 60 &\npkill -f 'sleep 60'":                "pkill",
		`for f in *(.); do :; done; pkill node`:          "pkill",
		`kill $(pgrep -f dashboard)`:                     "kill-searched",
		"kill `pgrep -f dashboard`":                      "kill-searched",
		`kill -9 "$(lsof -ti :3000)"`:                    "kill-searched",
		`kill $(ps aux | grep x | awk '{print 2}')`:      "kill-searched",
		`pgrep -f fixture | xargs kill`:                  "kill-searched",
		`ps aux | grep x | xargs -r kill -9`:             "kill-searched",
		`cat pids | xargs sudo kill`:                     "kill-searched",
		`pids=$(pgrep -f x); kill $pids`:                 "kill-searched",
		`export P="$(lsof -ti:80)"; kill ${P}`:           "kill-searched",
		`for p in $(pgrep x); do kill "$p"; done`:        "kill-searched",
		`pgrep x | while read p; do kill $p; done`:       "kill-searched",
		`while read -r p; do kill $p; done < <(pgrep x)`: "kill-searched",
		`kill -9 -1`:                                     "kill-everything",
		`kill -- -1`:                                     "kill-everything",
		`kill -- -12345`:                                 "kill-everything",
		`kill -TERM -12345`:                              "kill-everything",
		`kill -s TERM 0`:                                 "kill-everything",
		`kill 0`:                                         "kill-everything",
		`kill 123 -456`:                                  "kill-everything",
		`sudo kill -KILL -1`:                             "kill-everything",

		`kill 12345`:                        "",
		`kill -9 12345`:                     "",
		`kill -1 12345`:                     "",
		`kill -0 "$PID"`:                    "",
		`kill -s 0 12345`:                   "",
		`kill -TERM "$PID"`:                 "",
		`kill -- -"$PGID"`:                  "",
		`kill %1`:                           "",
		`server & P=$!; kill $P`:            "",
		`kill $(cat server.pid)`:            "",
		`ps -o command= -p 123 && kill 123`: "",
		`kill $P; sleep 1; ps aux | grep x`: "",
		`P=$(pgrep x); P=$!; kill $P`:       "",
		`grep pkill notes.md`:               "",
		`grep -E "pkill|killall" notes.md`:  "",
		`git commit -m "never use pkill"`:   "",
		`git commit -m "first; pkill node"`: "",
		"git commit -m 'one\npkill node'":   "",
		`echo 'kill $(pgrep x)'`:            "",
		`echo pkill`:                        "",
		`man pkill`:                         "",
		`command -v pkill`:                  "",
		`sudo grep pkill /var/log/x`:        "",
		`pgrep -f dashboard`:                "",
		"cat > notes.md <<'EOF'\npkill node\nkill -9 -1\nEOF": "",
		"cat <<EOF\npkill node\nEOF":                          "",
		`# pkill node`:                                        "",
		``:                                                    "",
		`trap 'pkill node' EXIT; sleep 1`:                     "pkill",
		`P=$(pgrep x); export P; kill $P`:                     "kill-searched",
		`trap - EXIT`:                                         "",
		"git commit -m \"$(cat <<'EOF'\nnever pkill\nEOF\n)\"": "",
		`bash -o pipefail -c 'pkill x'`:                        "pkill",
		`bash -euo pipefail -c 'pkill x'`:                      "pkill",
		`bash +o histexpand -c 'pkill x'`:                      "pkill",
		`bash -O extglob -c 'pkill x'`:                         "pkill",
		`bash --rcfile /dev/null -c 'pkill x'`:                 "pkill",
		`echo 'pkill x' | sh`:                                  "pkill",
		`printf 'cd /\npkill x\n' | sudo bash`:                 "pkill",
		"cat <<'EOF' | bash\npkill x\nEOF":                     "pkill",
		"cat <<'EOF' | tee log | bash\npkill x\nEOF":           "pkill",
		"bash -s -- arg <<'EOF'\npkill x\nEOF":                 "pkill",
		"bash -o pipefail <<'EOF'\npkill x\nEOF":               "pkill",
		`pgrep x | xargs -I{} sh -c 'kill {}'`:                 "kill-searched",
		`pgrep x | xargs -I{} bash -c 'sleep 1; kill -9 {}'`:   "kill-searched",
		`echo 'pkill x' | grep pkill`:                          "",
		`echo 'pkill x' | bash script.sh`:                      "",
		"cat <<'EOF' | bash -c 'cat'\npkill x\nEOF":            "",
	} {
		name, entry, ok := p.Forbidding(text)
		if name != want || ok != (want != "") || (ok && entry.Message == "") {
			t.Errorf("Forbidding(%q) = %q, %v, want %q", text, name, ok, want)
		}
	}
}

func TestForbiddenCommandsMergeByName(t *testing.T) {
	t.Parallel()
	p, err := Parse([]byte(smallProfile + `forbidden_commands:
  pkill: null
  killall: {message: ask first}
  force-push: {pattern: '^git push .*--force( |$)', message: no force}
`))
	if err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]string{
		`pkill node`:              "",
		`killall node`:            "ask first",
		`git push origin --force`: "no force",
	} {
		if _, entry, _ := p.Forbidding(text); entry.Message != want {
			t.Errorf("Forbidding(%q) message = %q, want %q", text, entry.Message, want)
		}
	}
}

func TestForbiddenCommandMustBeComplete(t *testing.T) {
	t.Parallel()
	for entry, want := range map[string]string{
		`{pattern: '(', message: no}`: "forbidden command x: pattern",
		`{message: no}`:               "forbidden command x: pattern is empty",
		`{pattern: a}`:                "forbidden command x: message is empty",
	} {
		_, err := Parse([]byte(smallProfile + "forbidden_commands:\n  x: " + entry + "\n"))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Parse(%s) = %v, want an error with %q", entry, err, want)
		}
	}
}
