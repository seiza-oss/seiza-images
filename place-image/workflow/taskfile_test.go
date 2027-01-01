package workflow

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A Taskfile says what the checks are, so none may come from elsewhere: Task would load one from an address. What a Taskfile includes
// is a folder of this repository, by its path in plain letters. Whatever this does not read is refused.

const repository = "../.."

var (
	// taskfile is each name that Task looks for, in letters of any size, since some disks make no difference.
	taskfile = regexp.MustCompile(`(?i)^taskfile(\.dist)?\.ya?ml$`)
	topKey   = regexp.MustCompile(`^(version|includes|vars|tasks):( |$)`)
	included = regexp.MustCompile(`^(?:  [\w-]+:|    (?:taskfile|dir): (\./[\w-]+(?:/[\w-]+)*))$`)
)

// foreignParts gives each line of a Taskfile by which something could come from outside the folder that it is in.
func foreignParts(text, folder string) (all []string) {
	if strings.ContainsAny(text, "\r\u0085\u2028\u2029") {
		all = append(all, "a line break that is not a newline")
	}
	top := ""
	for i, line := range lines(text) {
		if i == 0 && line != `version: "3"` {
			all = append(all, line) // so the keys at the left are the ones at the top
		}
		if !strings.HasPrefix(line, " ") {
			top = line
			if !topKey.MatchString(line) || strings.HasPrefix(line, "includes:") && line != "includes:" {
				all = append(all, line)
			}
			continue
		}
		if top != "includes:" {
			continue
		}
		m := included.FindStringSubmatch(line)
		if m == nil {
			all = append(all, line)
		} else if m[1] != "" {
			if at, err := os.Lstat(filepath.Join(folder, m[1])); err != nil || !at.IsDir() {
				all = append(all, line)
			}
		}
	}
	return all
}

func TestTaskfiles(t *testing.T) {
	found := 0
	err := filepath.WalkDir(repository, func(path string, e fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case e.IsDir() && (e.Name() == ".git" || e.Name() == ".claude"):
			return fs.SkipDir
		case !taskfile.MatchString(e.Name()):
			return nil
		}
		found++
		for _, line := range foreignParts(read(t, path), filepath.Dir(path)) {
			t.Errorf("%s: what is included has to be a folder here, as ./name, and this is not read: %s", path, line)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if found < 2 {
		t.Errorf("there are %d Taskfiles: this test does not look where it should", found)
	}
}

func TestForeignParts(t *testing.T) {
	text := read(t, repository+"/Taskfile.yml")
	const local = "    taskfile: ./place-image\n"
	if strings.Count(text, local) != 1 || strings.Count(text, "includes:\n") != 1 {
		t.Fatal("the cases below change nothing, or too much")
	}
	for name, changed := range map[string]string{
		"an address":                strings.Replace(text, local, "    taskfile: https://example.com/Taskfile.yml\n", 1),
		"an address of Git":         strings.Replace(text, local, "    taskfile: git@example.com:a/b.git//Taskfile.yml\n", 1),
		"an address in short":       strings.Replace(text, "includes:\n", "includes:\n  other: https://example.com/Taskfile.yml\n", 1),
		"an address in one line":    strings.Replace(text, "includes:\n", "includes:\n  other: {taskfile: https://example.com/Taskfile.yml}\n", 1),
		"all in one line":           strings.Replace(text, "includes:\n", "includes: {other: https://example.com/Taskfile.yml}\nvars:\n", 1),
		"an address in a variable":  strings.Replace(text, local, "    taskfile: '{{.WHERE}}'\n", 1),
		"an address on the next":    strings.Replace(text, local, "    taskfile:\n      https://example.com/Taskfile.yml\n", 1),
		"the key in quotes":         strings.Replace(text, "includes:\n", "\"includes\":\n", 1),
		"another document":          text + "---\nversion: \"3\"\n",
		"every key further in":      " " + strings.ReplaceAll(text, "\n", "\n "),
		"a folder above":            strings.Replace(text, local, "    taskfile: ../other\n", 1),
		"a folder that is not here": strings.Replace(text, local, "    taskfile: ./other\n", 1),
		"a file":                    strings.Replace(text, local, "    taskfile: ./LICENSE\n", 1),
		"an address after a CR":     strings.Replace(text, local, "    # note\r    taskfile: https://example.com/Taskfile.yml\n", 1),
	} {
		if len(foreignParts(changed, repository)) == 0 {
			t.Errorf("%s is not seen", name)
		}
	}
}
