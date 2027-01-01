package main

import (
	"archive/tar"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// These tests need the built image: PLACE_IMAGE is the place-image.tar that the task `build` wrote, and the task `try` sets it.

func builtFile(t *testing.T) string {
	t.Helper()
	path := os.Getenv("PLACE_IMAGE")
	if path == "" {
		t.Skip("PLACE_IMAGE names no image to try: README.md")
	}
	return path
}

// TestBuiltImage looks through the very file that would be given to others.
func TestBuiltImage(t *testing.T) {
	if err := lookAt(builtFile(t)); err != nil {
		t.Error(err)
	}
}

// tools uses each part of the image once, without a network, as the commands' user.
const tools = `set -eu; trap 'echo "failed at line $LINENO"' ERR
cd "$(mktemp -d)"; export HOME=$PWD
test "$(id -un)" = user
bash --version | head -1; git --version; rg --version | head -1; curl --version | head -1; gcc --version | head -1
node --version; echo "npm $(npm --version)"; echo "pnpm $(pnpm --version)"; python3 --version; python3 -m pip --version; go version
git init -q -b main .; echo needle > hay; git add .; git -c user.name=a -c user.email=a@example.com commit -qm one
test "$(git rev-list --count HEAD)" = 1; rg -q needle .
node -e 'require("crypto").createHash("sha256")'
python3 -m venv v; v/bin/pip --version >/dev/null; v/bin/python -c 'import ssl, sqlite3, zlib, ctypes, lzma'
printf 'module example.com/x\ngo 1.26\n' > go.mod
printf 'package x\nimport "testing"\nfunc TestX(t *testing.T) { go func() {}() }\n' > x_test.go
go vet .; go test -race .
echo "to be written to: $(find / -xdev \( -path /proc -o -path /sys -o -path /dev -o -path /tmp -o -path /var/tmp \) -prune -o ! -type l -writable -print 2>/dev/null | tr '\n' ' ')."
echo "with more rights: $(find / -xdev -type f -perm /6000 2>/dev/null | tr '\n' ' ')."
`

// TestInDocker: every tool works without a network, and nothing of the image can be written to.
func TestInDocker(t *testing.T) {
	path := builtFile(t)
	if os.Getenv("PLACE_IMAGE_DOCKER") == "" {
		t.Skip("PLACE_IMAGE_DOCKER is not set")
	}
	docker := func(args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("docker %.60q: %v\n%s", args, err, out)
		}
		return string(out)
	}
	const name = "place-image-test:tools"
	docker("import", "--platform", "linux/amd64", layerOfFile(t, path), name)
	t.Cleanup(func() { docker("image", "rm", name) })
	args := []string{"run", "--rm", "--name", "place-image-test-tools", "--network", "none", "--memory", "2g", "--cpus", "4",
		"--cap-drop", "ALL", "--user", "1000:1000"}
	for _, e := range environment {
		args = append(args, "--env", e)
	}
	said := docker(append(args, name, "/bin/bash", "-c", tools)...)
	t.Log(said)
	for _, line := range []string{"to be written to: .", "with more rights: ."} {
		if !strings.Contains(said, line) {
			t.Errorf("there is no line %q", line)
		}
	}
}

// layerOfFile takes the image's files, packed, out of the image: not every Docker loads the form that it has.
func layerOfFile(t *testing.T, path string) string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	layer := ""
	for r := tar.NewReader(f); ; {
		h, err := r.Next()
		if err != nil {
			t.Fatalf("the image's files: %v", err)
		}
		if layer != "" && h.Name == layer {
			to := filepath.Join(t.TempDir(), "layer.tar.gz")
			out, err := os.Create(to)
			if err != nil {
				t.Fatal(err)
			}
			defer out.Close()
			if _, err := io.Copy(out, r); err != nil {
				t.Fatal(err)
			}
			return to
		}
		if h.Size < 1<<20 {
			var manifest struct{ Layers []part }
			if json.NewDecoder(r).Decode(&manifest) == nil && len(manifest.Layers) == 1 { // it comes before the files
				layer = blob(manifest.Layers[0].Digest)
			}
		}
	}
}
