package workflow

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Everybody can propose a change here, and what is published is loaded by others. So each workflow is held twice: every line to a
// copy in testdata, so that no change goes unseen, and the copy to the rules below, so that a change of both does not break one of them.
// This is against mistakes. It does not stop somebody who changes the workflow, the copy and this file together: reading the change does.

const workflows = "../../.github/workflows"

func TestWorkflows(t *testing.T) {
	entries, err := os.ReadDir(workflows)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Error("there is no workflow: this test does not look where it should")
	}
	for _, e := range entries {
		text := read(t, filepath.Join(workflows, e.Name()))
		copied, err := os.ReadFile(filepath.Join("testdata", e.Name()))
		if err != nil {
			t.Errorf("%s has no copy in place-image/workflow/testdata: %v", e.Name(), err)
		} else if d := difference(text, unix(copied)); d != "" {
			t.Errorf("%s is not as its copy in place-image/workflow/testdata: %s\nRead the rules in workflow_test.go, then change both.", e.Name(), d)
		}
		for _, b := range breaches(text) {
			t.Errorf("%s: %s", e.Name(), b)
		}
	}
}

// onlyMain is the condition of every job that can write.
const onlyMain = "if: github.event_name == 'workflow_dispatch' && github.ref == 'refs/heads/main'"

// The rules.
const (
	unreadable  = "a form that this test does not read"
	secret      = "names a secret"
	trigger     = "starts by something else than a pull request or a person"
	machine     = "runs on another machine than ubuntu-latest"
	unpinned    = "uses an action without its commit"
	writes      = "a right to write that is not the publishing job's"
	anywhere    = "can write, and does not say that a person started it from main"
	runsBuilt   = "can write, and runs what was built or a program of this repository"
	noRights    = "does not say its rights"
	tokenInHand = "has the run's token in a job that cannot publish"
)

var (
	pinned   = regexp.MustCompile(`^uses: [\w.-]+/[\w./-]+@[0-9a-f]{40} # v\d+\.\d+\.\d+$`)
	plainKey = regexp.MustCompile(`^(- )?[A-Za-z_][\w-]*:( |$)`)
	// foreign starts a value that YAML reads otherwise than it looks: a map or a list on one line, an anchor, an alias, a tag.
	foreign = regexp.MustCompile(`^(- )?([\w-]+: +)?[{\[&*!?]`)
	// execution is what could run a file of the repository or of the image.
	execution = regexp.MustCompile(`\bgo (-C \S+ )?(run|test|build|generate|tool|install|vet)\b|\btask\b|\bdocker\b|\b(bash|sh|source|eval|exec|make|node|python3?|chmod)\b|(^|[\s;&|("'])\.{1,2}[/ ]|GITHUB_WORKSPACE|^uses: \./`)
)

// breaches gives each rule that a workflow breaks, with the line or the job.
func breaches(text string) (all []string) {
	say := func(rule, where string) { all = append(all, rule+": "+where) }
	var top, job, block string // the key at the left, the job, and the key in a job
	type rights struct{ write, main, said bool }
	jobs := map[string]*rights{}
	var names []string
	held := map[string][]string{} // the lines of a job
	script := -1                  // how far in the key is whose text goes over several lines
	topRights := false
	for _, raw := range lines(text) {
		in := len(raw) - len(strings.TrimLeft(raw, " "))
		line := strings.TrimSpace(raw)
		if regexp.MustCompile(`(?i)\bsecrets\b|\btojson\b`).MatchString(line) {
			say(secret, line)
		}
		if script >= 0 && in <= script {
			script = -1
		}
		if script >= 0 {
			held[job] = append(held[job], line)
			continue
		}
		if strings.Contains(raw, "\t") || foreign.MatchString(line) || !plainKey.MatchString(line) && !strings.HasPrefix(line, `- "`) {
			say(unreadable, line)
			continue
		}
		if strings.HasSuffix(line, "|") || strings.HasSuffix(line, ">") || strings.HasSuffix(line, "-") || strings.HasSuffix(line, "+") {
			if !strings.HasSuffix(line, ": |") {
				say(unreadable, line)
			}
			script = in
			if strings.HasPrefix(line, "- ") {
				script += 2
			}
		}
		if in == 0 {
			top, job, block = line, "", ""
			if line != "jobs:" && strings.HasPrefix(line, "jobs:") || strings.HasPrefix(line, "on: ") {
				say(unreadable, line)
			}
			if strings.HasPrefix(line, "permissions:") {
				topRights = true
			}
		}
		if top == "jobs:" && in == 2 {
			job, block = strings.TrimSuffix(line, ":"), ""
			jobs[job] = &rights{}
			names = append(names, job)
		}
		if job != "" && in == 4 {
			block = line
		}
		held[job] = append(held[job], line)
		bare := strings.TrimPrefix(line, "- ")

		switch {
		case top == "on:" && in == 2 && line != "pull_request:" && line != "workflow_dispatch:":
			say(trigger, line)
		case strings.HasPrefix(bare, "runs-on:") && bare != "runs-on: ubuntu-latest":
			say(machine, line)
		case strings.HasPrefix(bare, "uses:") && !pinned.MatchString(bare):
			say(unpinned, line)
		}
		if job != "" && in == 4 {
			switch {
			case line == onlyMain:
				jobs[job].main = true
			case strings.HasPrefix(line, "permissions:"):
				jobs[job].said = true
			}
		}
		// The rights themselves, and any given in one word, as `write-all`.
		ofTop, ofJob := strings.HasPrefix(top, "permissions:"), strings.HasPrefix(block, "permissions:")
		if (ofTop || ofJob) && line != "permissions:" && !strings.HasSuffix(line, ": read") && !strings.HasSuffix(line, ": none") {
			if ofJob && job == "publish" && line == "packages: write" {
				jobs[job].write = true
			} else {
				say(writes, strings.TrimSpace(job+" "+line))
			}
		}
	}
	if !topRights {
		say(noRights, "the workflow")
	}
	for _, name := range names {
		j := jobs[name]
		if !j.said {
			say(noRights, name)
		}
		if !j.write {
			for _, line := range held[name] {
				if regexp.MustCompile(`(?i)\bgithub\b.*\btoken\b`).MatchString(line) {
					say(tokenInHand, name+": "+line)
				}
			}
			continue
		}
		if !j.main {
			say(anywhere, name)
		}
		for _, line := range held[name] {
			if execution.MatchString(strings.TrimPrefix(line, "- ")) {
				say(runsBuilt, line)
			}
		}
	}
	return all
}

// TestBreaches breaks each rule by itself, in the workflow and in its copy alike: the one rule is named, and no other.
func TestBreaches(t *testing.T) {
	text := read(t, workflows+"/place-image.yml")
	const (
		person  = "  workflow_dispatch:\n"
		pull    = "  pull_request:\n"
		pin     = "actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5 # v7.1.0"
		build   = "  build:\n    runs-on: ubuntu-latest\n"
		publish = "    runs-on: ubuntu-latest\n    timeout-minutes: 30\n"
		readAll = "    timeout-minutes: 45\n    permissions:\n      contents: read\n"
		token   = "          TOKEN: ${{ github.token }}\n"
		script  = "          oras=\"$RUNNER_TEMP/oras/oras\"\n"
		cond    = "    needs: build\n    " + onlyMain + "\n"
		address = "          ADDRESS: ghcr.io/seiza-oss/place-image\n"
		try     = "        run: go -C tools tool task try TO=\"$RUNNER_TEMP/image\"\n"
	)
	for name, c := range map[string]struct{ old, new, rule string }{
		"a secret":                         {address, address + "          T: ${{ secrets.PUBLISH }}\n", secret},
		"a secret in a script":             {script, script + "          echo ${{ secrets['PUBLISH'] }}\n", secret},
		"all secrets at once":              {address, address + "          T: ${{ toJSON(github) }}\n", secret},
		"pull_request_target":              {pull, "  pull_request_target:\n", trigger},
		"a push":                           {person, person + "  push:\n", trigger},
		"a clock":                          {person, person + "  schedule:\n", trigger},
		"triggers in one line":             {person, person + "  push: {branches: [main]}\n", unreadable},
		"published from any branch":        {cond, "    needs: build\n    if: github.event_name == 'workflow_dispatch'\n", anywhere},
		"published by a pull request":      {cond, "    needs: build\n    if: github.ref == 'refs/heads/main' || github.event_name == 'pull_request'\n", anywhere},
		"published without a condition":    {cond, "    needs: build\n", anywhere},
		"the building job writes packages": {readAll, readAll + "      packages: write\n", writes},
		"the building job writes contents": {readAll, strings.Replace(readAll, "read", "write", 1), writes},
		"the building job writes all":      {readAll, "    timeout-minutes: 45\n    permissions: write-all\n", writes},
		"the building job says no rights":  {readAll, "    timeout-minutes: 45\n", noRights},
		"the workflow says no rights":      {"permissions:\n  contents: read\n\nconcurrency", "concurrency", noRights},
		"every job writes":                 {"permissions:\n  contents: read\n\nconcurrency", "permissions:\n  packages: write\n\nconcurrency", writes},
		"publishing writes more":           {"      packages: write\n", "      packages: write\n      contents: write\n", writes},
		"the building job has the token":   {try, "        env:\n" + token + try, tokenInHand},
		"a self-hosted machine":            {build, "  build:\n    runs-on: self-hosted\n", machine},
		"a self-hosted machine, listed":    {build, "  build:\n    runs-on: [self-hosted, linux]\n", unreadable},
		"a machine that a variable names":  {publish, strings.Replace(publish, "ubuntu-latest", "${{ vars.RUNS_ON }}", 1), machine},
		"a larger machine":                 {publish, strings.Replace(publish, "ubuntu-latest", "ubuntu-latest-16-cores", 1), machine},
		"an action by its tag":             {pin, "actions/setup-go@v7.1.0", unpinned},
		"an action by a branch":            {pin, "actions/setup-go@main # v7.1.0", unpinned},
		"an action by a short commit":      {pin, "actions/setup-go@d8cbb80 # v7.1.0", unpinned},
		"a commit without its tag":         {pin, "actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5", unpinned},
		"publishing runs the code here":    {script, script + "          go run ./make look \"$file\"\n", runsBuilt},
		"publishing runs a task":           {script, script + "          go -C tools tool task build\n", runsBuilt},
		"publishing runs Go elsewhere":     {script, script + "          go -C place-image run ./make look \"$file\"\n", runsBuilt},
		"publishing runs Task itself":      {script, script + "          task build\n", runsBuilt},
		"publishing runs a file":           {script, script + "          ./place-image/publish\n", runsBuilt},
		"publishing starts the image":      {script, script + "          docker run place-image\n", runsBuilt},
	} {
		t.Run(name, func(t *testing.T) {
			if n := strings.Count(text, c.old); n != 1 {
				t.Fatalf("%q is in the workflow %d times: this case changes nothing, or too much", c.old, n)
			}
			changed := strings.Replace(text, c.old, c.new, 1)
			if difference(changed, text) == "" {
				t.Error("it is the same as the copy")
			}
			found := breaches(changed)
			if len(found) == 0 || slices.ContainsFunc(found, func(b string) bool { return !strings.HasPrefix(b, c.rule+": ") }) {
				t.Errorf("want only %q, and there is %q", c.rule, found)
			}
		})
	}
	// As the whole file is refused once a line of it is another one, so is what no rule has a name for.
	for name, c := range map[string][2]string{
		"no comparison with digest.txt": {"          tar -xOf \"$file\" \"blobs/sha256/$digest\" | same \"the file\"\n", ""},
		"another digest":                {"$(cat place-image/digest.txt)", "$(cat \"$RUNNER_TEMP/image/digest.txt\")"},
		"another oras":                  {"ORAS_SHA256: a3f9", "ORAS_SHA256: b3f9"},
		"a step after a lone CR":        {script, "          # note\r          x\n" + script},
		"a step after a LS":             {script, "          # note\u2028          x\n" + script},
	} {
		if strings.Count(text, c[0]) != 1 || difference(strings.Replace(text, c[0], c[1], 1), text) == "" {
			t.Errorf("%s is not seen", name)
		}
	}
	if d := difference(strings.Replace(text, script, "          # why\n\n"+script, 1), text); d != "" {
		t.Errorf("a comment makes a difference: %s", d)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return unix(b)
}

func unix(b []byte) string { return strings.ReplaceAll(string(b), "\r\n", "\n") }

// lines is a workflow without blank lines and lines that are only a comment.
func lines(text string) (kept []string) {
	for line := range strings.SplitSeq(text, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			kept = append(kept, line)
		}
	}
	return kept
}

// difference is the first line in which got is not want, or nothing.
func difference(got, want string) string {
	// YAML may end a line at these, and lines does not: what follows one would pass as a comment.
	if i := strings.IndexAny(got, "\r\u0085\u2028\u2029"); i >= 0 {
		return fmt.Sprintf("line %d has a line break that is not a newline", 1+strings.Count(got[:i], "\n"))
	}
	g, w := append(lines(got), "the end"), append(lines(want), "the end")
	for i := range min(len(g), len(w)) {
		if g[i] != w[i] {
			return fmt.Sprintf("it has\n\t%s\nwhere the copy has\n\t%s", g[i], w[i])
		}
	}
	return ""
}
