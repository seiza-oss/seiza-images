# place-image

One Linux for the commands of coding agents, whatever the project: what a command finds before anything is set up.

| In it | |
|---|---|
| Debian 13, bash, Git, Python 3 with `pip` and `venv`, ripgrep, curl, gcc for C | From Debian's own packages; [`packages.txt`](packages.txt) has each version |
| Go, Node with npm, pnpm | From their makers |
| The commands' user | `user`, 1000:1000. It can write to nothing of the image but `/tmp` and `/var/tmp` |

- **gcc** is there since `go test -race` needs it, **pnpm** since Node brings none.
- **Not in it:** a C++ compiler, `make`, a browser, a database, and compiling with `-flto`.
- `pip install` works in a `venv` only: that is Debian's rule.
- For x64 only.

## Licences
The image says itself what is in it, under which licences and where the sources are: [`licences.txt`](licences.txt), in the image at
`/usr/share/doc/licences.txt`. The task `build` refuses an image in which the licence of any part is missing.

| | Licence | Sources |
|---|---|---|
| Debian's packages | Each its own: GPL, LGPL, BSD, MIT, PSF and others. In the image at `/usr/share/doc/<package>/copyright` | `snapshot.debian.org`, on the pinned day: exactly the versions of [`packages.txt`](packages.txt). `/etc/apt/sources.list` in the image names it |
| Go | BSD, 3 clauses | <https://go.dev/dl/>, and most of it in the image |
| Node | MIT, and those that its `LICENSE` names | <https://nodejs.org/dist/> |
| npm | Artistic License 2.0 | <https://github.com/npm/cli> |
| pnpm | MIT, and those that its `THIRD-PARTY-NOTICES.md` names | <https://github.com/pnpm/pnpm> |

## Building it
In the folder above this one, on Windows or Linux, with Go, Docker and the internet; no sign-in:

    go -C tools tool task build

The folder `place-image/built`, or the one of `TO=<full path>`, then has `place-image.tar`, a tar of the form
"[OCI image layout](https://github.com/opencontainers/image-spec/blob/main/image-layout.md)". It writes `packages.txt` and
[`digest.txt`](digest.txt) too, which are committed. The digest is that of the image's manifest, by which a registry has it as well.

**The same source gives the same digest.** The image is packed by the Go that the Dockerfile pins, since another one may pack the same files
to other bytes; `build` fetches that one if need be.

**Nothing of the computer that built it is in it.** Before `build` gives a file away it goes through all of it, unpacked: the names, the
links, the contents, the configuration and what the packing says. By itself, for a file from anywhere:

    go -C tools tool task place-image:look FILE=<full path>

- **It refuses** seiza's words and paths; this computer's name; the folders of the person, of the source, of the image, and the one that it is run in,
  with any drive and either slash; a missing licence; and in the configuration every key and every value that `build` does not write.
- **A word under six letters** (a computer named `atlas`, a folder `/src`) counts only where neither a letter nor a digit is beside it.
- **What it cannot look for is an error**: if this computer does not tell its name or a folder, if a folder is the top of a disk, or outside this
  module, where it does not find the source. Only `/root` and `/home/runner` are passed over, and nothing below
  them is: every Linux has the one and every machine of GitHub's the other, so they say nothing of anybody.
- **It does not see** the person's name alone, what is packed inside the image once more, and what is of another computer than the one it runs on.

## What is pinned
All of it, at the top of the [`Dockerfile`](Dockerfile) and nowhere else: the base by its digest, each download by its SHA-256, and Debian's
packages by a day of its archive, whose two lists have their sums there. A sum that does not fit ends the build. No step but apt's has a
network, and `TestAllIsPinned` refuses every line that it does not know.

    go -C tools tool task outdated

says what is old, and ends with an error if anything of the image is; of a newer Task it only tells. It asks go.dev, nodejs.org (the same major version), npm, Docker Hub and Debian (the
same release), and needs Docker. To take something newer, change its lines, build, and commit `packages.txt` and `digest.txt` with them:

| | Where its sum is |
|---|---|
| `GO`, `NODE` | <https://go.dev/dl/>, `https://nodejs.org/dist/v<version>/SHASUMS256.txt` |
| `PNPM` | npm has a SHA-512: compare that one, then take the SHA-256 of the same two files. It may be behind on purpose: a project that names another version loads that one |
| `SNAPSHOT` | The SHA-256 of `dists/trixie/InRelease` and `dists/trixie-security/InRelease` below `http://snapshot.debian.org/archive/debian/<time>` and `…/debian-security/<time>` |

## Publishing it
A maintainer starts [`place-image.yml`](../.github/workflows/place-image.yml) on `main`. What the tags mean is in the [first README](../README.md#place-image).

- **`build`** can only read. It builds the image, looks through it, compares it with `packages.txt` and `digest.txt`, uses every tool in it once
  without a network, and tries the upload with a registry on the same machine.
- **`publish`** alone can write packages, with the run's own token. Of the repository it has `digest.txt` and no other file. It compares the
  image with that, gives it to the registry, and asks the registry for it again.
- **The registry gets the very bytes that were built.** [`oras`](https://oras.land), pinned by its SHA-256, copies the manifest and its parts as they
  are, by the digest. A tool that packs them or writes the manifest anew would make another image.
- GitHub's label that ties an image to a repository is not in it, on purpose: it would change the digest with every address.

`workflow/workflow_test.go` holds every workflow of this repository to these rules. Each has a copy in `workflow/testdata`, and a change is made in both.
`workflow/taskfile_test.go` refuses a Taskfile that includes anything but a folder of this repository.

## Tests
The task `check` has what needs no image. `try` has the rest, with the `place-image.tar` that `build` made of the same source:

| | |
|---|---|
| `TestBuiltImage` | Nothing of seiza's or of this computer is in it, and every licence is |
| `TestInDocker` | Every tool works without a network, and nothing can be written to |
| `TestUpload` | The workflow's own lines give a registry on 127.0.0.1 the image, and its digest there is the same |
