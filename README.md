<p align="center">
  <img src="assets/blackhole-threats-readme-hero.svg" width="960" alt="blackhole-threats - threat feeds in, blackhole routes out. Text, JSON and local threat feeds, summarised and announced as ASN:666 blackholes. Stale ones are withdrawn.">
</p>

<p align="center">
  <a href="https://github.com/netspeedy/blackhole-threats/actions/workflows/build-and-validate.yml"><img src="https://img.shields.io/github/actions/workflow/status/netspeedy/blackhole-threats/build-and-validate.yml?branch=main&style=flat-square&label=validate" alt="Validate"></a>
  <a href="https://github.com/netspeedy/blackhole-threats/actions/workflows/container-image.yml"><img src="https://img.shields.io/github/actions/workflow/status/netspeedy/blackhole-threats/container-image.yml?branch=main&style=flat-square&label=container" alt="Container"></a>
  <a href="https://github.com/netspeedy/blackhole-threats/releases"><img src="https://img.shields.io/github/v/release/netspeedy/blackhole-threats?sort=semver&style=flat-square" alt="Release"></a>
  <a href="https://netspeedy.github.io/blackhole-threats/"><img src="https://img.shields.io/badge/APT-signed%20repo-A81D33?style=flat-square&logo=debian&logoColor=white" alt="APT Repository"></a>
  <a href="https://ghcr.io/netspeedy/blackhole-threats"><img src="https://img.shields.io/badge/GHCR-published-2088FF?style=flat-square&logo=github" alt="GHCR"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/netspeedy/blackhole-threats?style=flat-square&logo=go&logoColor=white&color=00ADD8" alt="Go version from go.mod"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-2EA043.svg?style=flat-square" alt="License"></a>
  <a href="https://buymeacoffee.com/soakes"><img src="https://img.shields.io/badge/Buy%20Me%20a%20Coffee-support-FFDD00?style=flat-square&logo=buymeacoffee&logoColor=000000" alt="Buy Me a Coffee"></a>
</p>

---

blackhole-threats turns threat feeds into remotely triggered blackhole (RTBH)
routes. It reads local files and HTTP(S) feeds in text, JSON, JSONL or NDJSON,
pulls out the IPv4 and IPv6 prefixes, summarises overlapping networks, and
announces the result to your BGP peers with a blackhole community, so the
routers downstream can drop that traffic.

It runs GoBGP in-process and keeps the routing model easy to audit. Every
refresh builds the route table it wants, withdraws what has gone stale and
announces only what is new or changed. If a feed fails, the routes for that
feed's community stay as they were rather than being flushed. Everything ships
from this repository: release binaries, a GHCR image, Debian packages and a
signed APT repository.

**Quick links:** [Install](#install) · [Try it](#try-it) · [Docs](https://netspeedy.github.io/blackhole-threats/) · [How it works](https://netspeedy.github.io/blackhole-threats/how-it-works/) · [Config keys](https://netspeedy.github.io/blackhole-threats/reference/configuration/) · [Releases](https://github.com/netspeedy/blackhole-threats/releases) · [Discussions](https://github.com/netspeedy/blackhole-threats/discussions)

## Install

### Signed APT repository

On a Debian-family host, use the signed APT repository; it's how I'd run it in
production. Along with a systemd unit, the package installs
`/usr/sbin/blackhole-threats`, `/etc/blackhole-threats.yaml`,
`/etc/default/blackhole-threats`, `/usr/share/man/man8/blackhole-threats.8.gz`
and `/usr/share/doc/blackhole-threats/examples/blackhole-threats.yaml`.

```bash
sudo install -d -m 0755 /etc/apt/keyrings
curl -fsSL https://netspeedy.github.io/blackhole-threats/blackhole-threats-archive-keyring.gpg \
  | sudo tee /etc/apt/keyrings/blackhole-threats-archive-keyring.gpg >/dev/null

curl -fsSL https://netspeedy.github.io/blackhole-threats/blackhole-threats-archive-keyring.fingerprint.txt

# Check it matches the fingerprint on https://netspeedy.github.io/blackhole-threats/installation/ before you go on.

sudo tee /etc/apt/sources.list.d/blackhole-threats.sources >/dev/null <<'EOF'
Types: deb deb-src
URIs: https://netspeedy.github.io/blackhole-threats/
Suites: stable
Components: main
Signed-By: /etc/apt/keyrings/blackhole-threats-archive-keyring.gpg
EOF

sudo apt update
sudo apt install blackhole-threats
```

The package enables the service and starts it with the example config. Once your
own config is in `/etc/blackhole-threats.yaml`, check it and restart:

```bash
sudo /usr/sbin/blackhole-threats -conf /etc/blackhole-threats.yaml -check-config
sudo systemctl restart blackhole-threats
sudo journalctl -u blackhole-threats -f
```

The [Debian package](https://netspeedy.github.io/blackhole-threats/guides/debian/)
guide in the docs covers the rest.

### Container image

The image is published to GitHub Container Registry for `linux/amd64` and
`linux/arm64`:

```bash
docker pull ghcr.io/netspeedy/blackhole-threats:latest
docker run -d \
  -p 179:179 \
  -v "$PWD/config:/config" \
  --name blackhole-threats \
  ghcr.io/netspeedy/blackhole-threats:latest
```

`latest` follows stable releases, and release candidates publish to `rc` as well
as their own `v*-rc.*` tag. The image runs on Debian trixie with the daemon as
its main process, logs structured lines to stdout, and reads its configuration
from `/config`. On first start it puts the sample config there for you to edit.
Because the daemon is process 1, `docker kill --signal=SIGUSR1 blackhole-threats`
refreshes the feeds and `docker stop` shuts it down cleanly. Flags after the
image name go to the daemon, so adding `-check-config` to a `docker run --rm`
checks a config and exits.

### From source

You'll need Go, at least the version `go.mod` asks for.

```bash
git clone https://github.com/netspeedy/blackhole-threats.git
cd blackhole-threats
make build
```

## Try it

Check the packaged configuration without starting BGP:

```bash
blackhole-threats -conf /etc/blackhole-threats.yaml -check-config
```

It checks the local ASN, the router ID, the BGP ports and every feed, then exits:

```text
configuration OK: 10 feed(s)
```

Before you put it on port 179 in production, copy
[`examples/blackhole-threats.yaml`](examples/blackhole-threats.yaml) and put in
your own local ASN, router ID, neighbors, feed URLs and communities. Run it once
with `-once` against a lab peer or an unprivileged local port, and check the
startup log shows the `local_as`, `router_id`, `peer_count` and
`default_community` you expect. Then enable the service. The
[quickstart](https://netspeedy.github.io/blackhole-threats/quickstart/) goes
through this with a local feed, and
[Operations](https://netspeedy.github.io/blackhole-threats/guides/operations/)
covers rollouts, manual refreshes, config changes and day-to-day running.

## Configuration

The YAML file has two main sections: `gobgp`, the GoBGP configuration, and
`feeds`, the threat intelligence sources. An optional `limits` section sets the
shortest prefix announced.

```yaml
gobgp:
  global:
    config:
      as: 64520
      routerid: "198.51.100.10"
      port: 1179
  neighbors:
    - config:
        neighboraddress: "198.51.100.1"
        peeras: 64520
        port: 1179

feeds:
  - url: https://team-cymru.org/Services/Bogons/fullbogons-ipv4.txt
    community: 64520:1101
```

Each feed takes a community written as `<as>:<action>`, with both parts in the
range 0-65535. Leave it out and the feed uses the default `<local ASN>:666`.
With a 4-byte local ASN, above 65535, there's no default, so every feed needs
its own community and blackhole-threats won't start until it has one.

A local file path works as a feed URL, and BGP ports default to 179 if you leave
them out. The router ID has to be an IPv4 address even when some neighbors are
IPv6. The example addresses come from documentation ranges, so replace them
before you deploy.
[Config keys](https://netspeedy.github.io/blackhole-threats/reference/configuration/)
in the docs has the full schema, and the example file is a fuller setup to copy
from.

## Runtime controls

```bash
blackhole-threats -conf /path/to/blackhole-threats.yaml -check-config
blackhole-threats -conf /path/to/blackhole-threats.yaml -once
blackhole-threats -conf /path/to/blackhole-threats.yaml -log-format json -log-level info
kill -USR1 <pid>
```

The daemon refreshes every two hours unless you set `-refresh-rate`, and `-feed`
adds a feed from the command line (repeat it for more). `SIGUSR1` refreshes the
feeds and reconciles the routes straight away, and so do `SIGHUP` and, on a
packaged install, `systemctl reload blackhole-threats`. None of them reloads the
YAML or the flags, so restart the process after a config change. Logs are
logfmt-style by default, which suits Docker, journald and syslog;
`-log-format json` switches to newline-delimited JSON.

## Feed behavior

A feed is a local file with no URI scheme, or an `http://` or `https://`
endpoint. In a text feed, blackhole-threats skips the usual comment styles and
takes the first IPv4 or IPv6 prefix on each line, and a bare IP address becomes a
host prefix. In JSON arrays, JSONL and NDJSON it looks for the common fields
`cidr`, `prefix`, `ip` and `address`.

Feeds that share a community are grouped, summarised and announced together, and
if any of them fails, that community keeps its last good routes. A feed that
gives no prefixes, such as an empty response or an HTML error page served with a
200, counts as failed unless it sets `allow_empty: true`. With the default
`limits`, a prefix shorter than `/8` for IPv4 or `/16` for IPv6, such as a stray
`0.0.0.0/0`, is dropped with a warning instead of announced, and summarising
never merges past the limits.
[Feeds and communities](https://netspeedy.github.io/blackhole-threats/how-it-works/feeds/)
and [Feed formats](https://netspeedy.github.io/blackhole-threats/reference/feed-formats/)
go into the details.

## Documentation

The full docs are on the [blackhole-threats docs site](https://netspeedy.github.io/blackhole-threats/):
installation, how a refresh turns feeds into routes, guides for the Debian
package, the container, router policy and operations, and a reference for every
flag, config key, feed format and log message. The files in [`docs/`](docs/README.md)
just point there, apart from [Release and publishing](docs/release-and-publishing.md),
which is the maintainers' notes on release candidates, promotion, the publish
workflows and the site.

## Releases and CI/CD

Every push to `main` runs Build and Validate. Once it passes, a release-bearing
change such as `feat:` or `fix:` tags a release candidate and publishes it as a
prerelease. If every release-bearing commit since the last stable release came
from Dependabot, Renovate or this repository's own workflows, the same run
promotes the candidate to stable, which publishes the APT repository and the
`latest` image. Otherwise it waits at the candidate: promote it with the Promote
Release Candidate workflow when you're happy with it. Pull requests only build,
test and package, and never see signing or publish credentials.

Every release has Linux tarballs for `amd64`, `arm64` and `arm`, Debian binary
packages for `amd64`, `arm64` and `armhf`, the Debian source package and GHCR
images. Stable releases also update the signed APT repository on GitHub Pages,
`deb-src` indexes included. The GitHub Release carries the tarballs, the packages
and a checksum file, without the dbgsym, buildinfo or changes files. When a new
minor version ships, the previous one's docs stay on the site under their own
path, such as `/blackhole-threats/v1.1/`.
[Release and publishing](docs/release-and-publishing.md) has the details.

## Contributing and support

If you'd like to contribute, keep route behavior easy to follow, keep packaging
and releases reproducible, and don't spring surprises in BGP policy or install
paths. When behavior changes, update the README, packaging, workflows and docs in
the same pull request. The [contributing guide](CONTRIBUTING.md) covers what to
test, release-note labels, and keeping workflows safe in a public repo.

Questions, deployment notes, feed ideas and roadmap talk are all welcome in
[GitHub Discussions](https://github.com/netspeedy/blackhole-threats/discussions).
Report security issues privately, as [SECURITY.md](SECURITY.md) describes.
[SUPPORT.md](SUPPORT.md), [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md),
[GOVERNANCE.md](GOVERNANCE.md), [ROADMAP.md](ROADMAP.md), [FUNDING.md](FUNDING.md)
and [OPEN_SOURCE_IMPACT.md](OPEN_SOURCE_IMPACT.md) cover the rest of how the
project runs.

blackhole-threats started as Eric Barkie's
[`ebarkie/blackhole-threats`](https://github.com/ebarkie/blackhole-threats),
published as Blackhole threats (with GoBGP), and the idea of announcing
threat-feed routes with GoBGP is his. I've carried it on with current Go
toolchains, packaging, container images and automated releases.

## Development

Before a code change goes in, run at least these:

```bash
make fmt-check
make vet
make test
make build
```

`make docker-build` builds the container image and `make package` builds the
Debian package. The [docs site](https://netspeedy.github.io/blackhole-threats/) is built with Astro and Starlight from
`website/`, and its [README](website/README.md) covers the `make website-*`
targets and how the site is published. If you add, rename or remove a flag,
update the CLI reference page in the same change: `TestCLIReferenceCoversEveryFlag`
in `cmd/blackhole-threats` fails until the page matches.

The banner, the social card, and the website's share card, mark and icons all
come from `scripts/readme/build_readme_hero.py`. Change them there and run
`make readme-hero` to rebuild the lot; you'll need `uv` and Chrome or Chromium.
GitHub has no API for social previews, so the social card is uploaded by hand in
the repository settings.

## License

Released under the [MIT License](LICENSE).
