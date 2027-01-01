# seiza-images

Public Linux images for [seiza](https://github.com/seiza-oss). Each has a folder and an address of its own.

| Image | What it is for |
|---|---|
| [`place-image`](place-image/README.md), `ghcr.io/seiza-oss/place-image` | The Linux in which the commands of coding agents run, each in a closed-off place |

## place-image
- **In it:** Debian 13 with bash, Git, Python 3, ripgrep, curl and gcc; Go; Node with npm; pnpm. For x64.
- **Not in it:** anything of seiza's own, a C++ compiler, `make`, a browser, a database.
- **Licences:** only open-source software, unchanged but for files that were left out. What is under which licence, and where the sources
  are, is in [`licences.txt`](place-image/licences.txt), which the image has at `/usr/share/doc/licences.txt`.

**Build it again and compare.** The same source gives the same image, to the byte. With Go, Docker and the internet:

    cd place-image
    go run ./make build <folder>
    git diff --exit-code digest.txt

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
What is in this repository: [Apache-2.0](LICENSE). What is in an image has its own licences, see there.
