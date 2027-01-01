package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// outdated asks where each part comes from what the newest is: for Node of the same major version, for Debian of the same release.
func outdated() (old []string, err error) {
	dir, err := source()
	if err != nil {
		return nil, err
	}
	pinned, err := pins(dir)
	if err != nil {
		return nil, err
	}
	compare := func(what, have string, newest string, bad error) {
		if bad == nil && newest == "" {
			bad = errors.New("no answer")
		}
		if bad != nil {
			err = errors.Join(err, fmt.Errorf("%s: %w", what, bad))
		} else if have != newest {
			old = append(old, fmt.Sprintf("%s: %s, and there is %s", what, have, newest))
		}
	}
	var goes []struct{ Version string }
	bad := get("https://go.dev/dl/?mode=json", &goes)
	newest := ""
	if len(goes) > 0 {
		newest = strings.TrimPrefix(goes[0].Version, "go")
	}
	compare("GO", pinned["GO"], newest, bad)

	var nodes []struct{ Version string }
	bad = get("https://nodejs.org/dist/index.json", &nodes)
	major, _, _ := strings.Cut(pinned["NODE"], ".")
	newest = ""
	for _, n := range nodes { // the newest first
		if v := strings.TrimPrefix(n.Version, "v"); strings.HasPrefix(v, major+".") {
			newest = v
			break
		}
	}
	compare("NODE", pinned["NODE"], newest, bad)

	var pnpm struct{ Version string }
	bad = get("https://registry.npmjs.org/pnpm/latest", &pnpm)
	compare("PNPM", pinned["PNPM"], pnpm.Version, bad)

	digest, bad := exec.Command("docker", "buildx", "imagetools", "inspect", "debian:"+pinned["DEBIAN"], "--format", "{{.Manifest.Digest}}").Output()
	compare("DEBIAN_DIGEST", pinned["DEBIAN_DIGEST"], strings.TrimSpace(string(digest)), bad)

	now, bad := debianNow("debian:"+pinned["DEBIAN"]+"@"+pinned["DEBIAN_DIGEST"], dir)
	if bad != nil {
		return old, errors.Join(err, fmt.Errorf("Debian's packages: %w", bad))
	}
	have, bad := os.ReadFile(filepath.Join(dir, packagesFile))
	if bad != nil {
		return old, errors.Join(err, bad)
	}
	return append(old, older(string(have), now)...), err
}

// older compares the packages in have, `name version` a line, with those in now.
func older(have string, now map[string]string) (old []string) {
	for _, line := range strings.Split(strings.TrimSpace(have), "\n") {
		name, version, _ := strings.Cut(strings.TrimSpace(line), " ")
		switch newest := now[name]; newest {
		case version:
		case "":
			old = append(old, fmt.Sprintf("SNAPSHOT: %s %s, and Debian has it no more", name, version))
		default:
			old = append(old, fmt.Sprintf("SNAPSHOT: %s %s, and there is %s", name, version, newest))
		}
	}
	return old
}

// debianNow asks Debian as it is now for the packages of packages.txt, in a container, since apt knows which of its versions counts.
func debianNow(base, dir string) (map[string]string, error) {
	list, err := os.Open(filepath.Join(dir, packagesFile))
	if err != nil {
		return nil, err
	}
	defer list.Close()
	cmd := exec.Command("docker", "run", "--rm", "-i", "--platform", "linux/amd64", base, "sh", "-c",
		`apt-get update >&2 && cut -d' ' -f1 | tr -d '\r' | xargs apt-cache policy`)
	cmd.Stdin, cmd.Stderr = list, os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	return candidates(string(out)), nil
}

// candidates reads what `apt-cache policy` says.
func candidates(policy string) map[string]string {
	now := map[string]string{}
	name := ""
	for _, line := range strings.Split(policy, "\n") {
		if n, ok := strings.CutSuffix(line, ":"); ok && !strings.HasPrefix(line, " ") {
			name = n
		} else if v, ok := strings.CutPrefix(line, "  Candidate: "); ok {
			now[name] = v
		}
	}
	return now
}

func get(url string, to any) error {
	client := http.Client{Timeout: time.Minute}
	r, err := client.Get(url)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, r.Status)
	}
	return json.NewDecoder(r.Body).Decode(to)
}
