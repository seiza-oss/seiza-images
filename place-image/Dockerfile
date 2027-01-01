# What is in the one public image for the places in which agents' commands run. Built by `go run ./make build`, not by hand: README.md.
#
# These lines are the only place where anything is pinned. `go run ./make outdated` says which are old, and reads them
# here: one `ARG NAME=value` a line. Only apt's step has a network, and TestAllIsPinned knows each of its commands.
ARG DEBIAN=trixie-slim
ARG DEBIAN_DIGEST=sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
# Debian as it was at that time. Its two InRelease files name the sum of the lists of packages, and those the sum of each package.
ARG SNAPSHOT=20261231T000000Z
ARG SNAPSHOT_SHA256=bfacad4ca61899ce20d4a0d439f29339f66541561b67506364efb88e27dee870
ARG SECURITY_SHA256=32b172a24c11398596dfd8541f8555728f98d0b91a50242bee18d4886fcc10bf
ARG GO=1.27.5
ARG GO_SHA256=174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91
ARG NODE=26.15.1
ARG NODE_SHA256=1866b4e5a0116e006cdffd40c32980429760613406df18fa5e8900efd0a662cd
ARG PNPM=12.30.1
ARG PNPM_SHA256=a9b3e7fecaed8b0948da2739d81946ad9b01576b615970eef267e3e7f6432104
ARG PNPM_LINUX_SHA256=a380c12cb70d0f40b1e632ca1d19d9c1be6b95bfa885df284e11b3e04c9eeeef

FROM debian:${DEBIAN}@${DEBIAN_DIGEST} AS debian
ARG SNAPSHOT
ARG SNAPSHOT_SHA256
ARG SECURITY_SHA256
# Debian's slim image leaves out what is in /usr/share/doc, and so the links by which some packages share a licence: the option brings it back.
# http, since Debian's slim image has no certificates yet. The sums and Debian's signature say what it is.
RUN set -eu; \
    key='check-valid-until=no signed-by=/usr/share/keyrings/debian-archive-keyring.pgp'; at=http://snapshot.debian.org/archive; \
    rm /etc/apt/sources.list.d/*; \
    echo "deb [$key] $at/debian/$SNAPSHOT trixie main" > /etc/apt/sources.list; \
    echo "deb [$key] $at/debian-security/$SNAPSHOT trixie-security main" >> /etc/apt/sources.list; \
    apt-get -o Acquire::Retries=5 update; \
    cd /var/lib/apt/lists; \
    echo "$SNAPSHOT_SHA256  $(ls *_archive_debian_*_InRelease)" | sha256sum -c -; \
    echo "$SECURITY_SHA256  $(ls *_archive_debian-security_*_InRelease)" | sha256sum -c -; \
    export DEBIAN_FRONTEND=noninteractive; \
    apt-get -o Acquire::Retries=5 upgrade -y; \
    apt-get -o Acquire::Retries=5 install -y --no-install-recommends -o Dpkg::Options::=--path-include=/usr/share/doc/* \
      ca-certificates curl gcc git libc6-dev python3 python3-pip python3-venv ripgrep
# The one user, by name. The image is public, so nothing in it has a name of seiza's. Without a password, so not by useradd, which writes today's date.
RUN --network=none echo 'user:x:1000:1000::/home/user:/bin/bash' >> /etc/passwd; echo 'user:x:1000:' >> /etc/group

FROM debian AS parts
ARG GO
ARG GO_SHA256
ARG NODE
ARG NODE_SHA256
ARG PNPM
ARG PNPM_SHA256
ARG PNPM_LINUX_SHA256
ADD --checksum=sha256:${GO_SHA256} https://go.dev/dl/go${GO}.linux-amd64.tar.gz /go.tgz
ADD --checksum=sha256:${NODE_SHA256} https://nodejs.org/dist/v${NODE}/node-v${NODE}-linux-x64.tar.gz /node.tgz
ADD --checksum=sha256:${PNPM_SHA256} https://registry.npmjs.org/pnpm/-/pnpm-${PNPM}.tgz /pnpm.tgz
ADD --checksum=sha256:${PNPM_LINUX_SHA256} https://registry.npmjs.org/@pnpm/exe.linux-x64/-/exe.linux-x64-${PNPM}.tgz /pnpm-linux.tgz
# Left out is what no build reads: Go's own tests, and Node's headers, which node-gyp loads for the version that it builds for.
RUN --network=none set -eu; \
    mkdir -p /parts/lib/node_modules/pnpm/node_modules/@pnpm/exe.linux-x64; cd /parts; \
    tar -xzf /go.tgz --no-same-owner --exclude=go/test --exclude=go/api --exclude=go/doc \
      --exclude='go/src/*_test.go' --exclude='go/src/*/testdata'; \
    tar -xzf /node.tgz --no-same-owner --strip-components=1 --wildcards '*/bin' '*/lib' '*/LICENSE'; \
    mkdir -p share/doc/node; mv LICENSE share/doc/node/; \
    cd lib/node_modules/pnpm; \
    tar -xzf /pnpm.tgz --no-same-owner --strip-components=1; \
    tar -xzf /pnpm-linux.tgz --no-same-owner --strip-components=1 -C node_modules/@pnpm/exe.linux-x64; \
    PATH=/parts/bin:$PATH node install.js; \
    mkdir -p /parts/share/doc/pnpm; mv node_modules/@pnpm/exe.linux-x64/LICENSE node_modules/@pnpm/exe.linux-x64/THIRD-PARTY-NOTICES.md /parts/share/doc/pnpm/; \
    rm -r node_modules; \
    for name in pnpm pn pnpx pnx; do ln -s "../lib/node_modules/pnpm/$name" "/parts/bin/$name"; done

FROM debian
COPY --from=parts /parts /usr/local
# Nothing of apt's that a place has no use for, nothing that gcc needs for -flto alone (66 MB), and nothing that a command could write to, but for /tmp and /var/tmp.
RUN --network=none set -eu; \
    rm -rf /var/lib/apt/lists/* /var/cache/* /var/log/* /tmp/* /etc/*-; \
    find /usr/share/doc -mindepth 2 ! -type d ! -name copyright -delete; find /usr/share/doc -mindepth 2 -type d -empty -delete; \
    rm /usr/bin/*lto-dump* /usr/libexec/gcc/*/*/lto1; \
    chmod 0755 /run/lock; chmod g-w /var/local /var/mail; \
    find / -xdev -type f -perm /6000 -exec chmod a-s {} +
# What is in here, under which licences, and where the sources are.
COPY --chmod=0644 licences.txt /usr/share/doc/licences.txt
