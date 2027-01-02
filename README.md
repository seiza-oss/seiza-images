![seiza: constellations joined by lines, with the name in brush strokes, 星座, せいざ, SEIZA](banner.webp)

# seiza-images

Public Linux images for [seiza](https://github.com/seiza-oss). Each has a folder and an address of its own.

| Image | What it is for |
|---|---|
| [`place-image`](place-image/README.md), `ghcr.io/seiza-oss/place-image` | The Linux in which the commands of coding agents run, each in a closed-off place |

## Commands
They stand in [`Taskfile.yml`](Taskfile.yml), for [Task](https://taskfile.dev), and do the same on Windows and on Linux. With Go alone, in this
folder; the first time it builds Task, which takes a minute or more:

    go -C tools tool task check

| Task | |
|---|---|
| `check` | The format, `go vet`, and every test that needs no image |
| `build` | The image into the folder `place-image/built`. Needs Docker |
| `try` | Each tool of the built image without a network, and its upload to a registry on this machine. Needs Docker |
| `outdated` | What is pinned here and is not the newest. Needs Docker |

- `--list` in place of a name lists them. Who has Task installed can write `task check`; the version that counts is the one in
  [`tools/go.mod`](tools/go.mod), which is a module of its own, so that the images' programs get none of what Task needs.
- `build` and `try` take another folder by its full path: `go -C tools tool task build TO=<folder>`.
- Each image has a Taskfile in its folder, which the first one includes. None is included from the network, and a test refuses it.

## place-image
- **In it:** Debian 13 with bash, Git, Python 3, ripgrep, curl and gcc; Go; Node with npm; pnpm. For x64.
- **Not in it:** anything of seiza's own, a C++ compiler, `make`, a browser, a database.
- **Licences:** only open-source software, unchanged but for files that were left out. What is under which licence, and where the sources
  are, is in [`licences.txt`](place-image/licences.txt), which the image has at `/usr/share/doc/licences.txt`.

**Build it again and compare.** The same source gives the same image, to the byte. With Go, Docker and the internet:

    go -C tools tool task build
    git diff --exit-code place-image/digest.txt

`digest.txt` is the digest by which the registry has the image too, `ghcr.io/seiza-oss/place-image@sha256:<digest>`.

**How it is published:** by [one workflow](.github/workflows/place-image.yml), on GitHub's own machines, only when a maintainer starts it,
and only from `main`. The job that builds cannot publish, and the one that publishes runs nothing that was built. A pull request builds and
tries the image, and publishes nothing.

| Tag | |
|---|---|
| The first 12 digits of the digest | Always that one image |
| `latest` | The one that was published last. It moves |

**A tag can be moved, a digest cannot.** Name the digest if it matters what you run; seiza goes by the digest alone.

## Licence
What is in this repository: [Apache-2.0](LICENSE). The picture at the top was made with an open-weight image model, and is under the same licence.
What is in an image has its own licences, see there.
