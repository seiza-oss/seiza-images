// Command make builds the public image of the places to one file, looks through it, and says which of its parts are out of date.
//
//	go run ./make build <folder>
//	go run ./make look <file>
//	go run ./make outdated
//
// The first and the last need Docker, and none publishes anything. README.md, beside the Dockerfile, says more.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

func main() {
	args, do := os.Args[1:], error(nil)
	switch {
	case len(args) == 2 && args[0] == "build":
		do = build(args[1])
	case len(args) == 2 && args[0] == "look":
		do = lookAt(args[1])
	case len(args) == 1 && args[0] == "outdated":
		old, err := outdated()
		os.Exit(tell(old, err, os.Stdout, os.Stderr))
	default:
		do = errors.New("usage: make build <folder> | make look <file> | make outdated")
	}
	if do != nil {
		fmt.Fprintln(os.Stderr, do)
		os.Exit(2)
	}
}

// tell says what is old, also if something could not be asked, and gives the status to end with.
func tell(old []string, err error, out, bad io.Writer) int {
	for _, line := range old {
		fmt.Fprintln(out, line)
	}
	switch {
	case err != nil:
		fmt.Fprintln(bad, err)
		return 2
	case len(old) > 0:
		return 1
	}
	fmt.Fprintln(out, "everything is the newest")
	return 0
}

const (
	imageFile    = "place-image.tar"
	packagesFile = "packages.txt"
	digestFile   = "digest.txt"
	licencesFile = "licences.txt"
)

// self is this package.
const self = "github.com/seiza-oss/seiza-images/place-image/make"

// source is the folder of the image, which this package lies in, if this is run in its module.
func source() (string, error) {
	out, err := exec.Command("go", "list", "-f", "{{.Dir}}", self).Output()
	if err != nil {
		return "", err
	}
	return filepath.Dir(strings.TrimSpace(string(out))), nil
}

var pin = regexp.MustCompile(`(?m)^ARG ([A-Z0-9_]+)=(\S+)\r?$`)

// pins are the Dockerfile's.
func pins(dir string) (map[string]string, error) {
	text, err := os.ReadFile(filepath.Join(dir, "Dockerfile"))
	if err != nil {
		return nil, err
	}
	all := map[string]string{}
	for _, m := range pin.FindAllStringSubmatch(string(text), -1) {
		all[m[1]] = m[2]
	}
	return all, nil
}

const snapshotTime = "20060102T150405Z"

func build(to string) (err error) {
	from, err := source()
	if err != nil {
		return err
	}
	pinned, err := pins(from)
	if err != nil {
		return err
	}
	if v := "go" + pinned["GO"]; runtime.Version() != v { // another Go may pack the same files to other bytes
		cmd := exec.Command("go", "run", self, "build", to)
		cmd.Env, cmd.Stdout, cmd.Stderr = nobodys(pinned["GO"]), os.Stdout, os.Stderr
		return cmd.Run()
	}
	at, err := time.Parse(snapshotTime, pinned["SNAPSHOT"])
	if err != nil {
		return err
	}
	if err := os.MkdirAll(to, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(to, "making-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(tmp)) }()
	give := filepath.Join(tmp, "context")
	if err := os.Mkdir(give, 0o755); err != nil {
		return err
	}
	licences, err := os.ReadFile(filepath.Join(from, licencesFile))
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(give, licencesFile), licences, 0o644); err != nil {
		return err
	}
	root := filepath.Join(tmp, "root.tar")
	if err := loud(exec.Command("docker", "build", "--platform", "linux/amd64", "--output", "type=tar,dest="+root,
		"-f", filepath.Join(from, "Dockerfile"), give)); err != nil {
		return err
	}
	part := filepath.Join(tmp, imageFile)
	f, err := os.Create(part)
	if err != nil {
		return err
	}
	digest, packages, err := pack(root, tmp, f, at)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err := lookAt(part); err != nil {
		return err
	}
	return deliver(part, to, from, digest, packages)
}

// nobodys is an environment in which nothing counts that the person has set for Go, there or by `go env -w`.
func nobodys(version string) []string {
	return append(os.Environ(), "GOENV=off", "GOFLAGS=", "GOWORK=off", "GOFIPS140=off", "GOEXPERIMENT=", "GOTOOLCHAIN=go"+version)
}

// deliver puts the file into the folder to. Its digest and the list of its packages are in the source, so they are written last, when the
// image that they are of is there.
func deliver(part, to, source, digest string, packages []string) error {
	path := filepath.Join(to, imageFile)
	if err := os.Rename(part, path); err != nil {
		return err
	}
	if err := errors.Join(os.WriteFile(filepath.Join(source, packagesFile), []byte(strings.Join(packages, "\n")+"\n"), 0o644),
		os.WriteFile(filepath.Join(source, digestFile), []byte(digest+"\n"), 0o644)); err != nil {
		return err
	}
	fmt.Println(digest, path)
	return nil
}

func loud(cmd *exec.Cmd) error {
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", strings.Join(cmd.Args, " "), err)
	}
	return nil
}
