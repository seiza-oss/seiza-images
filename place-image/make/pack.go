package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// environment is what every command in a place has from the image.
var environment = []string{"PATH=/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LANG=C.UTF-8"}

// The kinds of the parts of an image, as https://github.com/opencontainers/image-spec names them.
const (
	manifestKind = "application/vnd.oci.image.manifest.v1+json"
	configKind   = "application/vnd.oci.image.config.v1+json"
	layerKind    = "application/vnd.oci.image.layer.v1.tar+gzip"
	indexKind    = "application/vnd.oci.image.index.v1+json"
)

type part struct {
	Kind   string `json:"mediaType"`
	Digest string `json:"digest"`
	Size   int64  `json:"size"`
}

// command is what runs if nobody names another one. In a place somebody always does.
var command = []string{"/bin/bash"}

// pack writes the files in the tar root as an image of one layer to out, a tar of the form "OCI image layout". The same files give the
// same bytes: no time is later than at, and nothing says when, where or by whom it was made. digest is that of the manifest, by which
// a registry has the image too. tmp is a folder.
func pack(root, tmp string, out io.Writer, at time.Time) (digest string, packages []string, err error) {
	path := filepath.Join(tmp, "layer.tar.gz")
	files, layer, packages, err := layerOf(root, path, at)
	if err != nil {
		return "", nil, err
	}
	config, err := json.Marshal(map[string]any{
		"architecture": "amd64", "os": "linux", "created": at.Format(time.RFC3339),
		"config": map[string]any{"Env": environment, "Cmd": command},
		"rootfs": map[string]any{"type": "layers", "diff_ids": []string{"sha256:" + files}},
	})
	if err != nil {
		return "", nil, err
	}
	manifest, err := json.Marshal(map[string]any{
		"schemaVersion": 2, "mediaType": manifestKind, "config": partOf(configKind, config), "layers": []part{layer},
	})
	if err != nil {
		return "", nil, err
	}
	top := partOf(manifestKind, manifest)
	index, err := json.Marshal(map[string]any{"schemaVersion": 2, "mediaType": indexKind, "manifests": []part{top}})
	if err != nil {
		return "", nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", nil, err
	}
	defer f.Close()
	w := tar.NewWriter(out)
	for _, e := range []struct {
		name string
		size int64
		body io.Reader
	}{
		{"oci-layout", int64(len(layoutText)), strings.NewReader(layoutText)},
		{"index.json", int64(len(index)), bytes.NewReader(index)},
		{blob(top.Digest), top.Size, bytes.NewReader(manifest)},
		{blob(partOf("", config).Digest), int64(len(config)), bytes.NewReader(config)},
		{blob(layer.Digest), layer.Size, f},
	} {
		if err := w.WriteHeader(&tar.Header{Name: e.name, Mode: 0o644, Size: e.size, ModTime: at, Format: tar.FormatPAX}); err != nil {
			return "", nil, err
		}
		if _, err := io.Copy(w, e.body); err != nil {
			return "", nil, err
		}
	}
	return strings.TrimPrefix(top.Digest, "sha256:"), packages, w.Close()
}

const layoutText = `{"imageLayoutVersion":"1.0.0"}`

func blob(digest string) string { return "blobs/" + strings.Replace(digest, ":", "/", 1) }

func partOf(kind string, b []byte) part {
	sum := sha256.Sum256(b)
	return part{kind, "sha256:" + hex.EncodeToString(sum[:]), int64(len(b))}
}

// size counts what is written.
type size int64

func (s *size) Write(p []byte) (int, error) { *s += size(len(p)); return len(p), nil }

// layerOf writes the files of the tar root to the file at path, packed, and gives the digest of them unpacked, what the file is, and the
// Debian packages in it.
func layerOf(root, path string, at time.Time) (files string, layer part, packages []string, err error) {
	in, err := os.Open(root)
	if err != nil {
		return "", part{}, nil, err
	}
	defer in.Close()
	out, err := os.Create(path)
	if err != nil {
		return "", part{}, nil, err
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	unpacked, packed := sha256.New(), sha256.New()
	var n size
	zip := gzip.NewWriter(io.MultiWriter(out, packed, &n)) // its header has neither a name nor a time
	w := tar.NewWriter(io.MultiWriter(zip, unpacked))
	for r := tar.NewReader(in); ; {
		h, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", part{}, nil, err
		}
		when := h.ModTime
		if when.After(at) {
			when = at
		}
		clean := tar.Header{
			Typeflag: h.Typeflag, Name: h.Name, Linkname: h.Linkname, Size: h.Size, Mode: h.Mode, Uid: h.Uid, Gid: h.Gid,
			Devmajor: h.Devmajor, Devminor: h.Devminor, ModTime: when.Truncate(time.Second),
		}
		for key := range h.PAXRecords {
			if strings.HasPrefix(key, "SCHILY.xattr.") {
				return "", part{}, nil, fmt.Errorf("%s has %s: nothing here needs a right of its own", h.Name, key)
			}
		}
		if err := w.WriteHeader(&clean); err != nil {
			return "", part{}, nil, err
		}
		var body io.Reader = r
		var status strings.Builder
		if strings.TrimPrefix(h.Name, "./") == "var/lib/dpkg/status" {
			body = io.TeeReader(r, &status)
		}
		if _, err := io.Copy(w, body); err != nil {
			return "", part{}, nil, err
		}
		if status.Len() > 0 {
			packages = installed(status.String())
		}
	}
	if err := errors.Join(w.Close(), zip.Close()); err != nil {
		return "", part{}, nil, err
	}
	if len(packages) == 0 {
		return "", part{}, nil, errors.New("the image has no list of Debian's packages")
	}
	layer = part{layerKind, "sha256:" + hex.EncodeToString(packed.Sum(nil)), int64(n)}
	return hex.EncodeToString(unpacked.Sum(nil)), layer, packages, nil
}

// installed reads dpkg's own list: `name version`, sorted.
func installed(status string) (packages []string) {
	for _, part := range strings.Split(status, "\n\n") {
		var name, version string
		for _, line := range strings.Split(part, "\n") {
			if v, ok := strings.CutPrefix(line, "Package: "); ok {
				name = v
			}
			if v, ok := strings.CutPrefix(line, "Version: "); ok {
				version = v
			}
		}
		if name != "" {
			packages = append(packages, name+" "+version)
		}
	}
	slices.Sort(packages)
	return packages
}
