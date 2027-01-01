package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// file is one of the played files that the image is built to.
type file struct{ name, link, body string }

func open(git ...string) []file {
	files := []file{{name: "./etc/passwd", body: "user:x:1000:1000::/home/user:/bin/bash\n"}, {name: "./usr/bin/env", body: strings.Repeat("placeholder ", 9999)},
		{name: "./var/lib/dpkg/status", body: "Package: git\nVersion: 1\n"}}
	for _, l := range licences([]string{"git 1"}) {
		if !slices.Contains(git, l) {
			files = append(files, file{name: "." + l, body: "free"})
		}
	}
	return files
}

func packed(t *testing.T, files []file) []byte {
	t.Helper()
	root := filepath.Join(t.TempDir(), "root.tar")
	var b, out bytes.Buffer
	w := tar.NewWriter(&b)
	for _, f := range files {
		h := &tar.Header{Name: f.name, Linkname: f.link, Size: int64(len(f.body)), Typeflag: tar.TypeReg, Mode: 0o644}
		if f.link != "" {
			h.Typeflag = tar.TypeSymlink
		}
		if err := w.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, f.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := pack(root, t.TempDir(), &out, at); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// TestNothingOfOurs: what everybody can load has nothing of seiza's and of this computer, wherever it would be.
func TestNothingOfOurs(t *testing.T) {
	t.Parallel()
	words := append(slices.Clone(ours), word{"builder-7", false}, word{"atlas", true})
	try := func(what string, image []byte, want string) {
		t.Helper()
		found, err := look(bytes.NewReader(image), words)
		if err != nil {
			t.Errorf("%s: %v", what, err)
		} else if all := strings.Join(found, "\n"); want == "" && all != "" || !strings.Contains(all, want) {
			t.Errorf("%s: %q", what, all)
		}
	}
	try("open tools", packed(t, open()), "")
	try("a longer word that has the short one in it", packed(t, append(open(), file{name: "./atlas2", body: "atlases"})), "")
	long := strings.Repeat("long/", 30)
	for what, c := range map[string]struct {
		file file
		want string
	}{
		"a program of ours":       {file{name: "./seiza-x"}, `/seiza-x has the word "seiza" in its path`},
		"a folder of a place":     {file{name: "./place/x"}, "/place/x is a path of a place"},
		"a link to one":           {file{name: "./x", link: "/place"}, "/place is a path of a place"},
		"a word in a file":        {file{name: "./x", body: strings.Repeat("-", 32<<10-3) + "SeiZa" + strings.Repeat("-", 99)}, `in or near /x is the word "seiza"`},
		"a path in a program":     {file{name: "./x", body: "\x7fELF\x00/place/home\x00"}, `the word "/place/home"`},
		"the computer's name":     {file{name: "./etc/hostname", body: "BUILDER-7\n"}, `in or near /etc/hostname is the word "builder-7"`},
		"its short name":          {file{name: "./etc/hostname", body: "atlas\n"}, `in or near /etc/hostname is the word "atlas"`},
		"a short name as a path":  {file{name: "./srv/atlas"}, `/srv/atlas has the word "atlas" in its path`},
		"a long name in two bits": {file{name: "./" + long + "seiza/" + long + "x"}, "in its path"},
	} {
		try(what, packed(t, append(open(), c.file)), c.want)
	}
	for _, missing := range licences([]string{"git 1"}) {
		try("no "+missing, packed(t, open(missing)), "there is no "+missing)
	}
}

func TestThere(t *testing.T) {
	t.Parallel()
	names := map[string]string{"/d/base/copyright": "", "/d/base": "", "/d/a": "base", "/d/b": "/d/a", "/d/none": "gone", "/d/round": "round"}
	for name, want := range map[string]bool{"base": true, "a": true, "b": true, "none": false, "round": false, "x": false} {
		if there(names, "/d/"+name+"/copyright") != want {
			t.Errorf("%s: not %v", name, want)
		}
	}
}

// TestSaysNoMore: the texts, the packing and the tar say nothing that they need not.
func TestSaysNoMore(t *testing.T) {
	t.Parallel()
	layer := func(h gzip.Header) []byte {
		var b bytes.Buffer
		z := gzip.NewWriter(&b)
		z.Header = h
		w := tar.NewWriter(z)
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	type part struct {
		header tar.Header
		body   []byte
	}
	good := part{tar.Header{Name: "blobs/sha256/2"}, layer(gzip.Header{})}
	for what, c := range map[string]struct {
		parts []part
		want  string
	}{
		"a label":               {[]part{good, {tar.Header{Name: "blobs/sha256/1"}, []byte(`{"config":{"Labels":{"a":"b"}}}`)}}, `"config.Labels"`},
		"a history":             {[]part{good, {tar.Header{Name: "blobs/sha256/1"}, []byte(`{"history":[{"created_by":"x"}]}`)}}, `"history"`},
		"a name":                {[]part{good, {tar.Header{Name: "index.json"}, []byte(`{"manifests":[{"annotations":{"a":"b"}}]}`)}}, `"manifests.annotations"`},
		"a word in a value":     {[]part{good, {tar.Header{Name: "blobs/sha256/1"}, []byte(`{"config":{"Env":["A=/seiza"]}}`)}}, `the file has the word "seiza"`},
		"a secret":              {[]part{good, {tar.Header{Name: "blobs/sha256/1"}, []byte(`{"config":{"Env":["LANG=C.UTF-8","GITHUB_TOKEN=ghp_x"]}}`)}}, `"config.Env" is "GITHUB_TOKEN=ghp_x"`},
		"another command":       {[]part{good, {tar.Header{Name: "blobs/sha256/1"}, []byte(`{"config":{"Cmd":["/bin/sh"]}}`)}}, `"config.Cmd" is "/bin/sh"`},
		"a remark as a time":    {[]part{good, {tar.Header{Name: "blobs/sha256/1"}, []byte(`{"created":"by me"}`)}}, `"created" is "by me"`},
		"a key that is twice":   {[]part{good, {tar.Header{Name: "blobs/sha256/1"}, []byte(`{"os":"x","os":"linux"}`)}}, `"os" is "x"`},
		"more behind the end":   {[]part{good, {tar.Header{Name: "blobs/sha256/1"}, []byte(`{"os":"linux"} "x"`)}}, "more behind its end"},
		"a remark as layout":    {[]part{good, {tar.Header{Name: "oci-layout"}, []byte("x")}}, `oci-layout says "x"`},
		"another file":          {[]part{good, {tar.Header{Name: "notes"}, []byte("x")}}, "there is a file notes"},
		"two layers":            {[]part{good, good}, "it has 2 layers"},
		"no layer":              {nil, "it has 0 layers"},
		"somebody's name":       {[]part{good, {tar.Header{Name: "oci-layout", Uname: "me"}, nil}}, `belongs to "me"`},
		"a comment in the tar":  {[]part{good, {tar.Header{Name: "oci-layout", PAXRecords: map[string]string{"comment": "x"}}, nil}}, `has "comment"`},
		"a name in the packing": {[]part{{tar.Header{Name: "blobs/sha256/2"}, layer(gzip.Header{Name: "x"})}}, "the layer's packing"},
		"a time in the packing": {[]part{{tar.Header{Name: "blobs/sha256/2"}, layer(gzip.Header{ModTime: time.Unix(1, 0)})}}, "the layer's packing"},
	} {
		var b bytes.Buffer
		w := tar.NewWriter(&b)
		for _, p := range c.parts {
			p.header.Size, p.header.Mode, p.header.Typeflag = int64(len(p.body)), 0o644, tar.TypeReg
			if err := w.WriteHeader(&p.header); err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write(p.body); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		found, err := look(&b, ours)
		if err != nil || !strings.Contains(strings.Join(found, "\n"), c.want) {
			t.Errorf("%s: %q, %v", what, found, err)
		}
	}
}

func TestWordsOf(t *testing.T) {
	t.Parallel()
	words, err := wordsOf("Atlas.home.example", map[string]string{"a": `C:\Users\Name`, "b": "/home/name/x/", "c": "/srv", "d": "/root"})
	if err != nil {
		t.Fatal(err)
	}
	want := []word{{"atlas", true}, {`/users/name`, false}, {`\users\name`, false}, {`\\users\\name`, false},
		{"/home/name/x", false}, {`\home\name\x`, false}, {`\\home\\name\\x`, false}, {"/srv", true}, {`\srv`, true}, {`\\srv`, true}}
	by := func(a, b word) int { return strings.Compare(a.text, b.text) }
	slices.SortFunc(words, by)
	slices.SortFunc(want, by)
	if !slices.Equal(words, want) {
		t.Errorf("%+v", words)
	}
	for _, c := range []struct{ host, folder string }{{"", "/home/name"}, {".x", "/home/name"}, {"atlas", "/"}, {"atlas", `C:\`}, {"atlas", ""}} {
		if words, err := wordsOf(c.host, map[string]string{"a": c.folder}); err == nil {
			t.Errorf("%q and %q cannot be looked for, and nobody says so: %+v", c.host, c.folder, words)
		}
	}
	// What every machine of GitHub's has says nothing, and a folder below it does, or one that only begins with the same letters.
	words, err = wordsOf("builder-7", map[string]string{"a": "/home/runner", "b": "/home/runner/work/x", "c": "/home/runner2"})
	if err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]bool{
		"/home/runner/.cache/y": false, "/home/runner": false, "/home/runner/work/other": false,
		"/home/runner/work/x/main.go": true, `\home\runner\work\x`: true, "/home/runner2": true,
	} {
		found := false
		f := &finder{words: words, say: func(string) { found = true }}
		if _, err := f.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
		if found != want {
			t.Errorf("%s is found: %v, want %v", text, found, want)
		}
	}
}

// TestSeenHowever: a folder is found however another program writes it.
func TestSeenHowever(t *testing.T) {
	t.Parallel()
	words, err := wordsOf("atlas", map[string]string{"a": `C:\Users\Name`})
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{`C:\Users\Name\x`, "c:/users/name", "/c/Users/name/x", "/mnt/c/Users/name", `"C:\\Users\\Name"`} {
		found := false
		f := &finder{words: words, say: func(string) { found = true }}
		if _, err := f.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
		if !found {
			t.Errorf("%s is not seen", text)
		}
	}
}

// TestCannotLook: what this computer does not tell cannot be looked for, and then the image is refused. Not parallel: it changes the environment.
func TestCannotLook(t *testing.T) {
	image := filepath.Join(t.TempDir(), imageFile)
	if err := os.WriteFile(image, packed(t, open()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := lookAt(image); err != nil {
		t.Fatal(err)
	}
	for what, hide := range map[string]func(t *testing.T){
		"the person's folder":      func(t *testing.T) { t.Setenv("HOME", ""); t.Setenv("USERPROFILE", "") },
		"the folder of the source": func(t *testing.T) { t.Chdir(t.TempDir()) }, // outside the module
	} {
		t.Run(what, func(t *testing.T) {
			hide(t)
			if err := lookAt(image); err == nil || !strings.Contains(err.Error(), "was not looked through: "+what) {
				t.Errorf("%v", err)
			}
		})
	}
}

func TestFinder(t *testing.T) {
	t.Parallel()
	words := []word{{"seiza", false}, {"x", false}, {"atlas", true}}
	for text, want := range map[string][]string{
		"..SEIZA..\xff\xffseiza.": {"seiza", "seiza"}, "aseizab": {"seiza"}, "seiz": nil,
		"atlas": {"atlas"}, ".Atlas.": {"atlas"}, "\xffatlas\n": {"atlas"}, "atlases atlas": {"atlas"}, "1atlas atlas1 atlasatlas": nil, "my-atlas-2": {"atlas"},
	} {
		for _, step := range []int{1, 2, 3, 5, 6, 7} {
			var said []string
			f := &finder{words: words, say: func(w string) { said = append(said, w) }}
			for rest := []byte(text); len(rest) > 0; {
				n := min(step, len(rest))
				if _, err := f.Write(rest[:n]); err != nil {
					t.Fatal(err)
				}
				rest = rest[n:]
			}
			f.end()
			if !slices.Equal(said, want) {
				t.Errorf("%q by %d: %q", text, step, said)
			}
		}
	}
}
