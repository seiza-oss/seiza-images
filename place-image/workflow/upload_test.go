package workflow

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// registry is the program of a registry, https://github.com/distribution/distribution, version 3.
const registry = "registry@sha256:b16f50434f3fc0f545c4b340b166b0d80f229c027859729bff1407396d006586"

// TestUpload runs the very lines that publish the image, with the built image and a registry that is played on 127.0.0.1. They compare
// what the registry has with digest.txt. Nothing leaves this computer; oras is fetched, as the workflow does it.
func TestUpload(t *testing.T) {
	image := os.Getenv("PLACE_IMAGE")
	if image == "" || os.Getenv("PLACE_IMAGE_DOCKER") == "" {
		t.Skip("PLACE_IMAGE names no image to try, or PLACE_IMAGE_DOCKER is not set: README.md")
	}
	text := read(t, workflows+"/place-image.yml")
	try := func(args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
		return string(out), err
	}
	docker := func(args ...string) string {
		t.Helper()
		out, err := try(args...)
		if err != nil {
			t.Fatalf("docker %.60q: %v\n%s", args, err, out)
		}
		return out
	}
	full := func(path string) string {
		t.Helper()
		path, err := filepath.Abs(path)
		if err != nil {
			t.Fatal(err)
		}
		return path
	}

	const played, runner = "place-image-test-registry", "place-image-test-upload"
	docker("run", "-d", "--rm", "--name", played, "--memory", "1g", "--env", "REGISTRY_HTTP_ADDR=127.0.0.1:5000", registry)
	t.Cleanup(func() { docker("rm", "-f", "-v", played) })
	// The runner's machine: the registry's own network, so that 127.0.0.1 is the same one.
	docker("run", "-d", "--rm", "--name", runner, "--network", "container:"+played, "--memory", "1g",
		"--env", "RUNNER_TEMP=/tmp/runner", "--env", "GITHUB_ACTOR=somebody", "--workdir", "/work",
		"--volume", full(image)+":/tmp/runner/image/place-image.tar:ro", "--volume", full("../digest.txt")+":/work/place-image/digest.txt:ro",
		"--entrypoint", "sleep", builder, "1200")
	t.Cleanup(func() { docker("rm", "-f", "-v", runner) })
	step := func(name string, env ...string) (string, error) {
		t.Helper()
		args := []string{"exec"}
		for _, e := range env {
			args = append(args, "--env", e)
		}
		return try(append(args, runner, "bash", "-c", script(t, text, name))...)
	}
	version, sum := value(t, text, "ORAS"), value(t, text, "ORAS_SHA256")
	if out, err := step("Fetch oras", "ORAS="+version, "ORAS_SHA256="+strings.Repeat("0", 64)); err == nil {
		t.Errorf("another oras was taken:\n%s", out)
	}
	if out, err := step("Fetch oras", "ORAS="+version, "ORAS_SHA256="+sum); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	const address = "localhost:5000/seiza-oss/place-image" // oras speaks http to this name alone
	out, err := step("Publish", "ADDRESS="+address, "TOKEN=x")
	t.Log(out)
	if err != nil {
		t.Fatal(err)
	}
	// Asked once more, and not by the lines that are tried.
	digest := strings.TrimSpace(read(t, "../digest.txt"))
	for _, tag := range []string{digest[:12], "latest"} {
		said := docker("exec", runner, "curl", "-sSfI", "-H", "Accept: application/vnd.oci.image.manifest.v1+json",
			"http://127.0.0.1:5000/v2/seiza-oss/place-image/manifests/"+tag)
		if !strings.Contains(strings.ToLower(said), "docker-content-digest: sha256:"+digest) {
			t.Errorf("%s: the registry says\n%s", tag, said)
		}
	}
	// An image that is not the one of digest.txt is not given to anybody.
	docker("exec", runner, "bash", "-c", "echo "+strings.Repeat("0", 64)+" > /tmp/other && mkdir -p /tmp/w/place-image && cp /tmp/other /tmp/w/place-image/digest.txt")
	if out, err := try("exec", "--workdir", "/tmp/w", "--env", "ADDRESS=localhost:5000/other", "--env", "TOKEN=x", runner, "bash", "-c", script(t, text, "Publish")); err == nil {
		t.Errorf("another image was published:\n%s", out)
	}
	if out, err := try("exec", runner, "curl", "-sSf", "http://127.0.0.1:5000/v2/other/tags/list"); err == nil {
		t.Errorf("there is something of another image: %s", out)
	}
}

// builder has bash, curl, tar and sha256sum, as GitHub's machines do.
const builder = "buildpack-deps@sha256:0ef1f7985094f84de459839374fcab108f9d03dd4b324b68bdc6daf7a7905f4c"

// script is the text of a step's `run: |`.
func script(t *testing.T, text, step string) string {
	t.Helper()
	_, rest, ok := strings.Cut(text, "      - name: "+step+"\n")
	if ok {
		rest, _, _ = strings.Cut(rest, "\n      - ")
		_, rest, ok = strings.Cut(rest, "        run: |\n")
	}
	if !ok {
		t.Fatalf("there is no script of a step %q", step)
	}
	var b strings.Builder
	for line := range strings.SplitSeq(rest, "\n") {
		if line != "" && !strings.HasPrefix(line, "          ") {
			break
		}
		b.WriteString(strings.TrimPrefix(line, "          ") + "\n")
	}
	return b.String()
}

// value is what a step's environment gives a name.
func value(t *testing.T, text, name string) string {
	t.Helper()
	_, rest, ok := strings.Cut(text, "          "+name+": ")
	if !ok {
		t.Fatalf("there is no %s", name)
	}
	rest, _, _ = strings.Cut(rest, "\n")
	return strings.Trim(rest, `"`)
}
