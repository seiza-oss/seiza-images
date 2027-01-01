package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// lookAt refuses an image that has anything of seiza's or of this computer in it, or no licences: everybody may load it.
func lookAt(file string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	mine, err := here(filepath.Dir(file))
	if err != nil {
		return fmt.Errorf("%s was not looked through: %w", file, err)
	}
	found, err := look(f, append(slices.Clone(ours), mine...))
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	if len(found) > 0 {
		return fmt.Errorf("%s must not be given to others:\n%s", file, strings.Join(found, "\n"))
	}
	return nil
}

// word is what is looked for, in small letters. A short one counts only if it stands alone, with neither a letter nor a digit beside it.
type word struct {
	text  string
	alone bool
}

// ours are words of seiza's.
var ours = []word{{text: "seiza"}, {text: "dstout"}, {text: "/place/home"}, {text: "/place/work"}, {text: "/place/tmp"}}

// here are the words of this computer: its name, and the folders of the person, of the source and of what is made. What cannot be found
// out cannot be looked for, and that is an error.
func here(made string) (words []word, err error) {
	host, err := os.Hostname()
	if err != nil {
		return nil, fmt.Errorf("this computer's name: %w", err)
	}
	folders := map[string]string{}
	// In this order, so that the same thing missing is always the same error: without the person's folder, go may not find the source either.
	for _, f := range []struct {
		what string
		ask  func() (string, error)
	}{
		{"the person's folder", os.UserHomeDir},
		{"this folder", os.Getwd},
		{"the folder of the source", source},
		{"the folder of the image", func() (string, error) { return filepath.Abs(made) }},
	} {
		if folders[f.what], err = f.ask(); err != nil {
			return nil, fmt.Errorf("%s: %w", f.what, err)
		}
	}
	return wordsOf(host, folders)
}

const short = 6

// everybodys are folders that say nothing of anybody: every Linux has the first, and every machine of GitHub's the second, so programs
// that their makers build there have its name in them. Only the folder itself is passed over: one below it is looked for, whole.
var everybodys = []string{"/root", "/home/runner"}

// wordsOf has a folder without its drive, which other programs write in other ways: `C:\`, `/c/`, `/mnt/c/`.
func wordsOf(host string, folders map[string]string) (words []word, err error) {
	add := func(text string) {
		if w := (word{strings.ToLower(text), len(text) < short}); !slices.Contains(words, w) {
			words = append(words, w)
		}
	}
	first, _, _ := strings.Cut(host, ".")
	if first == "" {
		return nil, fmt.Errorf("this computer's name is %q, and cannot be looked for", host)
	}
	add(first) // with what comes after it, it is found as well
	// In one order, so that the same folders give the same error.
	for _, what := range slices.Sorted(maps.Keys(folders)) {
		folder := folders[what]
		if slices.Contains(everybodys, folder) {
			continue
		}
		if len(folder) >= 2 && folder[1] == ':' {
			folder = folder[2:]
		}
		folder = strings.TrimRight(strings.ReplaceAll(folder, `\`, `/`), `/`)
		if folder == "" {
			return nil, fmt.Errorf("%s is the top of a disk, and cannot be looked for", what)
		}
		add(folder)
		add(strings.ReplaceAll(folder, `/`, `\`))
		add(strings.ReplaceAll(folder, `/`, `\\`))
	}
	return words, nil
}

// look goes through all of an image, packed or not, for words, and for anything that says more of it than it has to.
func look(file io.Reader, words []word) (found []string, err error) {
	say := func(format string, a ...any) {
		if len(found) < 50 {
			found = append(found, fmt.Sprintf(format, a...))
		}
	}
	names := map[string]string{} // of a link, where it leads to
	var packages []string
	outer := &finder{words: words, say: func(word string) { say("the file has the word %q", word) }}
	all := io.TeeReader(file, outer)
	r := tar.NewReader(all)
	layers := 0
	for {
		h, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		tells(h, say)
		if h.Name == "oci-layout" {
			if b, err := io.ReadAll(io.LimitReader(r, 1<<10)); err != nil || string(b) != layoutText {
				say("oci-layout says %q", b)
			}
			continue
		}
		if h.Name != "index.json" && !strings.HasPrefix(h.Name, "blobs/sha256/") {
			say("there is a file %s beside the image", h.Name)
			continue
		}
		start := make([]byte, 2)
		if n, err := io.ReadFull(r, start); err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, fmt.Errorf("%s has %d bytes: %w", h.Name, n, err)
		}
		body := io.MultiReader(bytes.NewReader(start), r)
		if bytes.Equal(start, []byte{0x1f, 0x8b}) {
			layers++
			if packages, err = lookInside(body, words, names, say); err != nil {
				return nil, fmt.Errorf("%s: %w", h.Name, err)
			}
			continue
		}
		text, err := io.ReadAll(io.LimitReader(body, 1<<20+1))
		if err != nil {
			return nil, err
		}
		if len(text) > 1<<20 {
			return nil, fmt.Errorf("%s is too large to be looked through", h.Name)
		}
		d := json.NewDecoder(bytes.NewReader(text))
		d.UseNumber()
		if err := says(d, "", func(key, value string) {
			if form := told[key]; form == nil {
				say("%s says %q", h.Name, key)
			} else if !form.MatchString(value) {
				say("%s says that %q is %q", h.Name, key, value)
			}
		}); err != nil {
			return nil, fmt.Errorf("%s: %w", h.Name, err)
		}
		if _, err := d.Token(); err != io.EOF {
			say("%s has more behind its end", h.Name)
		}
	}
	if _, err := io.Copy(io.Discard, all); err != nil {
		return nil, err
	}
	outer.end()
	if layers != 1 {
		say("it has %d layers, and not one", layers)
	}
	for _, name := range licences(packages) {
		if !there(names, name) {
			say("there is no %s, so a licence is missing", name)
		}
	}
	return found, nil
}

// told is all that the texts of the image may say: each key, and the form of its values. "{" is the value of what has keys of its own.
var told = func() map[string]*regexp.Regexp {
	exactly := func(all ...string) string {
		for i, s := range all {
			all[i] = regexp.QuoteMeta(s)
		}
		return strings.Join(all, "|")
	}
	const digest, number, object = "sha256:[0-9a-f]{64}", "[0-9]{1,12}", `\{`
	forms := map[string]string{
		"schemaVersion": "2", "mediaType": exactly(manifestKind, indexKind), "created": "[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:]{8}Z",
		"architecture": "amd64", "os": "linux",
		"manifests": object, "manifests.mediaType": exactly(manifestKind), "manifests.digest": digest, "manifests.size": number,
		"layers": object, "layers.mediaType": exactly(layerKind), "layers.digest": digest, "layers.size": number,
		"config": object, "config.mediaType": exactly(configKind), "config.digest": digest, "config.size": number,
		"config.Env": exactly(slices.Clone(environment)...), "config.Cmd": exactly(slices.Clone(command)...),
		"rootfs": object, "rootfs.type": "layers", "rootfs.diff_ids": digest,
	}
	all := map[string]*regexp.Regexp{}
	for key, form := range forms {
		all[key] = regexp.MustCompile("^(" + form + ")$")
	}
	return all
}()

// says calls say for each value in a text, with the keys that lead to it, also for a key that is there twice.
func says(d *json.Decoder, key string, say func(key, value string)) error {
	t, err := d.Token()
	if err != nil {
		return err
	}
	switch t {
	case json.Delim('{'):
		if key != "" {
			say(key, "{")
			key += "."
		}
		for d.More() {
			name, err := d.Token()
			if err != nil {
				return err
			}
			if err := says(d, key+name.(string), say); err != nil {
				return err
			}
		}
	case json.Delim('['):
		for d.More() {
			if err := says(d, key, say); err != nil {
				return err
			}
		}
	default:
		say(key, fmt.Sprint(t))
		return nil
	}
	_, err = d.Token()
	return err
}

// tells is for what a tar can say of whoever wrote it.
func tells(h *tar.Header, say func(string, ...any)) {
	if h.Uname != "" || h.Gname != "" {
		say("%s belongs to %q of %q", h.Name, h.Uname, h.Gname)
	}
	for key := range h.PAXRecords {
		if key != "path" && key != "linkpath" && key != "size" {
			say("%s has %q", h.Name, key)
		}
	}
}

func lookInside(packed io.Reader, words []word, names map[string]string, say func(string, ...any)) (packages []string, err error) {
	zip, err := gzip.NewReader(packed)
	if err != nil {
		return nil, err
	}
	if zip.Name != "" || zip.Comment != "" || len(zip.Extra) > 0 || !zip.ModTime.IsZero() {
		say("the layer's packing has a name, a time or a comment: %+v", zip.Header)
	}
	now := ""
	inner := &finder{words: words, say: func(word string) { say("in or near %s is the word %q", now, word) }}
	all := io.TeeReader(zip, inner)
	for r := tar.NewReader(all); ; {
		h, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		now = path.Clean("/" + h.Name)
		names[now] = ""
		if h.Typeflag == tar.TypeSymlink {
			names[now] = h.Linkname
		}
		tells(h, say)
		for _, p := range []string{now, h.Linkname} {
			// A long name lies in two pieces in a tar.
			f := &finder{words: words, say: func(word string) { say("%s has the word %q in its path", p, word) }}
			_, _ = f.Write([]byte(p))
			f.end()
			if p == "/place" || strings.HasPrefix(p, "/place/") {
				say("%s is a path of a place", p)
			}
		}
		if now == "/var/lib/dpkg/status" {
			b, err := io.ReadAll(r)
			if err != nil {
				return nil, err
			}
			packages = installed(string(b))
		}
	}
	_, err = io.Copy(io.Discard, all)
	inner.end()
	return packages, err
}

// there says whether there is such a file, maybe by way of links from its folder to another: Debian's packages share a licence so.
func there(names map[string]string, name string) bool {
	for range 10 {
		if _, ok := names[name]; ok {
			return true
		}
		dir, file := path.Split(name)
		dir = path.Clean(dir)
		to := names[dir]
		if to == "" {
			return false
		}
		if !path.IsAbs(to) {
			to = path.Join(path.Dir(dir), to)
		}
		name = path.Join(to, file)
	}
	return false
}

// licences are the files that have to be there, one for each part.
func licences(packages []string) []string {
	all := []string{"/usr/share/doc/licences.txt", "/usr/local/go/LICENSE", "/usr/local/share/doc/node/LICENSE",
		"/usr/local/lib/node_modules/npm/LICENSE", "/usr/local/share/doc/pnpm/LICENSE",
		"/usr/local/share/doc/pnpm/THIRD-PARTY-NOTICES.md"}
	for _, p := range packages {
		name, _, _ := strings.Cut(p, " ")
		all = append(all, "/usr/share/doc/"+name+"/copyright")
	}
	return all
}

// finder says which of the words come by, whatever the size of their letters and wherever a write ends.
type finder struct {
	words []word
	say   func(word string)
	left  []byte
}

func (f *finder) Write(p []byte) (int, error) {
	keep := 0
	for _, w := range f.words {
		keep = max(keep, len(w.text)+1) // and the byte before it
	}
	old := len(f.left)
	f.left = append(f.left, p...)
	small := lower(f.left)
	for _, w := range f.words {
		if w.passes(small, old) {
			f.say(w.text)
		}
	}
	f.left = append(f.left[:0], f.left[max(0, len(f.left)-keep):]...)
	return len(p), nil
}

// end is for a word at the very end, which may stand alone.
func (f *finder) end() { _, _ = f.Write([]byte{0}) }

// passes says whether the word ends in the new bytes of b, which begin at old. One that has to stand alone is seen with the byte after it.
func (w word) passes(b []byte, old int) bool {
	after := 0
	if w.alone {
		after = 1
	}
	for from := max(0, old-len(w.text)-after+1); ; from++ {
		at := bytes.Index(b[min(from, len(b)):], []byte(w.text))
		if at < 0 {
			return false
		}
		from += at
		end := from + len(w.text)
		if !w.alone {
			return true
		}
		if end == len(b) {
			return false
		}
		if (from == 0 || !letter(b[from-1])) && !letter(b[end]) {
			return true
		}
	}
}

// letter is for bytes in small letters. What is above ASCII is taken for none, so a word beside it is found.
func letter(c byte) bool { return 'a' <= c && c <= 'z' || '0' <= c && c <= '9' }

// lower is for bytes that may be no text: bytes.ToLower would change how many there are.
func lower(p []byte) []byte {
	small := make([]byte, len(p))
	for i, c := range p {
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		small[i] = c
	}
	return small
}
