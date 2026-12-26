# Repository Guidelines

## Project Structure & Module Organization

This repository is a single Go module with first-party packaging and release
automation.

- Keep the executable entrypoint in `cmd/blackhole-threats/`.
- Keep application code under `internal/`; do not add new top-level Go packages
  at the repo root.
- Keep root-level files for module, build, packaging, release metadata, and
  open-source project health only: `go.mod`, `go.sum`, `Makefile`,
  `Dockerfile`, `README.md`, `LICENSE`, `CONTRIBUTING.md`,
  `CODE_OF_CONDUCT.md`, `SECURITY.md`, `SUPPORT.md`, `GOVERNANCE.md`,
  `FUNDING.md`, `ROADMAP.md`, `OPEN_SOURCE_IMPACT.md`, and repo config files
  belong at the root because local tooling, GitHub community-profile checks, and
  funding reviewers expect them there.
- `internal/buildinfo` is the canonical location for version, commit, and build
  date metadata injected at build time.
- `internal/config` owns YAML loading, feed definitions, and BGP community
  parsing.
- `internal/feed` owns feed retrieval, text/JSON parsing, and prefix
  summarisation.
- `internal/bgp` owns GoBGP lifecycle and route announce/withdraw logic.
- Keep operator-facing sample configuration in `examples/`.
- Keep container runtime assets under `packaging/container/`; the Docker image
  root filesystem and its entrypoint script belong there, not inline in the
  workflow files.
- Keep Debian packaging metadata in `debian/`.
- Keep release and repository automation scripts in `scripts/`.
- Treat `website/` as a first-party release surface, not a throwaway demo. It
  is the blackhole-threats documentation, built with Astro and Starlight, and
  the front of the signed APT repository, which shares its Pages root. The
  pages are Markdown and MDX in `website/src/content/docs`.
- User-facing documentation lives in the site, not in `docs/`. The files in
  `docs/` are pointers kept so old links still land somewhere; don't add guides
  there. Releasing, publishing and other steps only the owner takes are
  recorded in this file, under Versioning, Release, and Packaging Rules and
  GitHub Actions & Public Repo Security, and stay out of the README, `docs/`,
  `website/README.md`, `CONTRIBUTING.md` and the site. Package ownership is
  recorded in the bullets above.
- When flags, defaults, config keys, feed parsing, log messages, signals, exit
  codes, install paths or service behaviour change, update the matching site
  pages in the same change, and the README where it covers the same thing.
  `TestCLIReferenceCoversEveryFlag` in `cmd/blackhole-threats/docs_test.go`
  fails when a flag is added or removed without updating
  `website/src/content/docs/reference/cli.mdx`.
- The mark, the README banner, the social cards and the site's icons all come
  from `scripts/readme/build_readme_hero.py` via `make readme-hero`, which
  needs `uv` and Chrome or Chromium (set `CHROME` if it isn't found). Change the
  generator, not the generated files. If the headline's words change, measure
  them again with `uv run scripts/readme/measure_headline.py`. GitHub has no API
  for social previews, so a changed `assets/blackhole-threats-social-card.png`
  is uploaded by hand under Settings > General > Social preview.
- Each sidebar group has its own colour and icon, and each header tab owns
  some of the groups and shows only those in its sidebar. Both are in
  `website/src/lib/sections.ts`, matched to the sidebar in
  `website/astro.config.mjs` by label, so adding or renaming a group means
  updating `sections` and `tabs` there.
- The site's components and styles are shared with the other netspeedy docs
  sites, so their classes, custom properties and elements use the neutral
  `ns-` prefix and they don't name blackhole-threats. s3ctl's site is the
  standard, so carry design changes over from there rather than diverging.
  What's particular to blackhole-threats (its name, description, links, footer
  columns and the home page's directory line) lives in
  `website/src/lib/site.ts`, and the pages written for it are
  `HomeTop.astro`, `InstallTabs.astro` and `src/pages/404.astro`, alongside the
  content, `astro.config.mjs`, `src/lib/sections.ts` and the palette and mark
  colours in `theme.css`. Keep it that way, so a change to a shared file can be
  copied between the sites as it is.
- The docs are versioned by release line. Only the latest line lives in
  `website/src/content/docs`; never copy pages into per-version folders. When a
  new minor ships, Release Assets rebuilds the outgoing line from git with
  `SITE_ARCHIVE=vX.Y`, which serves it under `/blackhole-threats/vX.Y/`, and
  both Pages workflows publish it beside the latest through
  `scripts/download-docs-archives.sh`. Keep page links root-relative
  (`/blackhole-threats/...`): archived builds rewrite them into their own line.
  Links to the APT files (`dists/`, `pool/`, the keyring and its fingerprint)
  are absolute URLs, because they're published beside the build rather than in
  it.
- Keep the website out of `.github/`: Dependabot stopped being able to open npm
  pull requests for manifests under `.github/` in June 2026 (its create-PR call
  is rejected as "invalid or unauthorized changes").
- Retired files should be removed from the working tree rather than left behind
  as dead alternatives.

## Build, Test, and Development Commands

- Format Go code:
  ```bash
  make fmt
  ```
- Check formatting without rewriting files:
  ```bash
  make fmt-check
  ```
- Run static validation:
  ```bash
  make vet
  ```
- Run tests:
  ```bash
  make test
  ```
- Build the local binary:
  ```bash
  make build
  ```
- Build a cross-compiled binary:
  ```bash
  make build-cross GOOS=linux GOARCH=arm64 OUTPUT=dist/blackhole-threats-linux-arm64
  ```
- Build the container image locally:
  ```bash
  make docker-build
  ```
- Build the Debian package locally:
  ```bash
  make package
  ```
- Build the docs site, then validate the built output (pages, search index,
  icons, share card, every internal link and whether the svgo override in
  `website/package.json` is still needed). The check reads `website/dist`, so
  it always runs after the build. The build is `astro build --force`, which
  logs "data store cleared": Astro notices config changes but not edits to the
  Markdown plugins in `website/src/lib`, so a cached build could keep pages
  rendered by the old code:
  ```bash
  make website-install
  make website-build
  make website-check
  ```
- When `make website-check` says the svgo override can go or holds svgo back,
  remove or update it in the same pull request as the svgo bump, usually
  Dependabot's, with a freshly written `website/package-lock.json`. Never
  remove it on its own while svgo still wants the old css-what major, which
  would bring the unpatched css-what back.
- Drive the site in headless Chrome: the theme controls, the header and its
  tabs, the version menu and an archived line. It builds its own latest and
  archived copies under `website/.test/`, so it needs no release metadata:
  ```bash
  make website-test
  ```
- Screenshot the built site in both themes at desktop and phone widths:
  ```bash
  make website-capture
  ```
- Serve the site with live reload while editing pages with `make website-dev`.
  When Astro detects an agent it starts the server in the background and
  returns, so stop it afterwards with `cd website && npx astro dev stop`.
  `website/README.md` summarises the folder and its targets for contributors;
  keep it in step when either changes, and keep publishing details out of it.
- When editing the APT repository builder, at minimum syntax-check it:
  ```bash
  bash -n scripts/build-apt-repository.sh
  ```

## Coding Style & Naming Conventions

- Follow `.editorconfig`: Markdown, YAML, and JSON use 2-space indentation;
  Makefiles use tabs.
- Always run `gofmt`; do not hand-format Go code.
- Prefer small, focused internal packages with clear ownership rather than large
  shared utility layers.
- Keep public surface area small; prefer `internal/...` over adding new exported
  packages unless there is a clear reason.
- Prefer explicit, wrapped errors that preserve the failing path or operation.
- Keep logging operator-focused and actionable.
- Keep configuration examples realistic and ready to copy, not placeholder-heavy.
- Prefer descriptive workflow filenames and workflow `name:` values such as
  `build-and-validate.yml` or `publish-apt-repository.yml`; avoid vague names
  like `ci.yml` when the workflow has a narrower responsibility.
- Keep file and directory names stable when they are referenced by packaging,
  workflows, or documentation.

## Logging

The daemon follows the netspeedy logging standard. As it applies here:

- `internal/logging` is the one formatter, installed on logrus as a hook. Formats:
  `console` (the default) and `json`. `-log-format` picks it, or `LOG_FORMAT`
  when the flag isn't given, the same variable the container entrypoint reads.
  An unknown format logs one WARN and falls back to `console`; that includes
  `logfmt`, which 1.2.3 dropped.
- A console line is `<time> <LEVEL> <component> <message>[ | <fields>]`: UTC to
  the second, the level padded to 5 and the component to 10. Levels are `DEBUG`,
  `INFO`, `WARN` and `ERROR`; logrus's panic and fatal print `ERROR`, and trace
  prints `DEBUG`. Components are `server`, `config`, `feed`, `refresh` and
  `gobgp`, plus `entrypoint` in the container script. Every line of a multi-line
  value gets the full prefix.
- When stdout or stderr is the stream `JOURNAL_STREAM` names (compared by
  device and inode), every line on it starts with the sd-daemon priority (`<3>`
  to `<7>`), which journald strips. Console lines also drop the time; JSON keeps
  it.
- INFO and DEBUG go to stdout, WARN and ERROR to stderr, in one write per event
  under a lock that GoBGP's logger shares.
- Call sites use `logging.With(component, key, value, ...)`, so fields keep the
  order given; the error from `WithError` goes last. Messages are short
  sentence-case event phrases, always worded the same, and field names are
  snake_case, from the standard's shared list where one fits. Pass durations as
  `time.Duration` and times as `time.Time`, and let the formatter write them.
- The daemon starts with `logging.Started`, the headline and settings block;
  `-once` logs one `Run started` line instead. The headline names the release
  without a candidate's `-rc.N`, and the block's first setting is `Build:`, the
  exact build with its commit (`buildinfo.Build`). `Status` is logged hourly with
  `state=serving`, the peers up out of configured, the routes announced and the
  last and next refresh. Every refresh ends with exactly one
  `Refresh finished | result=...`, and a failed one logs an ERROR with `error=`
  first. Results are `success`, `failed` and `stopped`. A failed feed is a WARN
  and the refresh still succeeds, with `failed_feeds`, unless every feed failed:
  then it logs ERROR `All feeds failed` and ends `result=failed`, though every
  community keeps its routes and the exit behaviour doesn't change.
- GoBGP's lines pass through with the `gobgp` component and GoBGP's own text and
  fields (keys lower-cased); only its levels are mapped.
- No secrets in logs: every URL the logs print goes through
  `logging.RedactURL`, which masks the password and every query-string value
  as `xxxxx` and keeps the parameter names, and every error that can quote one
  through `logging.RedactURLError`, including the config's feed errors.
- `internal/logging/formatter_test.go` is the format contract test. Don't add
  tests of wording.
- The container entrypoint's `log` helper is the POSIX `sh` one from
  netspeedy/containers' `genssl/genssl.sh`, copied unchanged after
  `component=entrypoint`, so it does console, `LOG_FORMAT=json` and the journal
  the same way. Change it there and copy it back.
- When a message or field changes, update `reference/logs.md` and every site
  page and README section that quotes it, the home page sample in
  `HomeTop.astro`, and the log greps in Build and Validate's smoke test and the
  container workflow's bootstrap and signal checks.

## Versioning, Release, and Packaging Rules

- The default branch is `main`.
- Stable release tags are `v<major>.<minor>.<patch>` and prerelease tags are
  `v<major>.<minor>.<patch>-rc.<n>`; do not invent a parallel tag scheme
  without updating the workflows, README, and this file together.
- Local and CI builds derive version metadata from git and inject it through
  linker flags into `internal/buildinfo`; do not hardcode release versions in Go
  source files.
- `go.mod` tracks the minimum supported Go version for source builds and Debian
  packaging. Keep it buildable with the Go toolchain shipped by Debian trixie
  unless the Debian packaging strategy changes deliberately.
- GitHub Actions source builds may track the current stable Go release
  separately from `go.mod`, and the Docker build stage keeps its own pinned
  `GO_VERSION` in `Dockerfile`. Do not use the `go` directive in `go.mod` as a
  proxy for "latest CI Go version".
- Current release automation publishes Linux binaries for `amd64`, `arm64`, and
  `arm`, Debian binary packages for `amd64`, `arm64`, and `armhf`, Debian
  source package artifacts for tagged releases, and signed APT metadata
  including source indexes.
- Keep GitHub Release assets curated for operators: upload the runtime tarballs,
  non-dbgsym Debian packages, `sha256sums.txt`, and the Debian source package
  trio, but do not attach maintainer-oriented byproducts such as `-dbgsym`,
  `.buildinfo`, `.changes`, or a duplicate `release-notes.md` asset.
- `main` auto-cuts release candidates after `Build and Validate` succeeds and
  validates the prerelease asset and container publish paths. If every
  release-bearing commit since the last stable release came from Dependabot,
  Renovate or this repository's workflows (`scripts/automated-only.sh`), it
  then promotes the candidate to stable on the same commit and waits for the
  stable publish workflows (release assets, container image, APT repository).
  A release-bearing change a person merged waits at the candidate until
  someone runs `Promote Release Candidate`, so keep `main` releasable.
- `scripts/automated-only.sh` counts a commit as a bot's only when GitHub
  signed it as well as named it: the author email is one it lists, GitHub's
  commits API reports the commit verified, and GitHub's `web-flow` committed
  it, as on a squash merge. Anyone who can push can type a bot's email into a
  commit, so the email alone proves nothing. The script asks GitHub through
  `gh`, so its step needs `GH_TOKEN`, and a commit it gets no answer about
  counts as a person's. It's byte-identical to the copies in the other
  netspeedy release repositories; change them together.
- The release workflow's Debian changelog commit goes to `main` through
  GitHub's `createCommitOnBranch` (`scripts/github-commit.sh`), so GitHub
  signs it; don't `git push` a commit to `main` from a workflow.
- Pull requests are squash-merged only. Merge commits and rebase merges are
  off in the repository settings, because both keep each commit's own author,
  which would let a commit naming Dependabot reach `main`.
- `Promote Release Candidate` takes the candidate's tag (`prerelease_tag`,
  such as `v1.2.3-rc.2`), tags the same commit stable and waits for the stable
  publish workflows. It also finishes an automatic promotion that failed
  partway.
- To replay a publish for an existing tag, dispatch Release Assets, Container
  Image or Publish Signed Debian Repository from `main` with
  `release_ref=<tag>`. Don't re-run the tag's old run: it runs the workflow as
  it was at that tag. A replayed APT publish names its tag in the run's title,
  which is how Deploy Pages Site finds the release it published.
- A stable release is healthy only when Release Assets, Container Image and
  Publish Signed Debian Repository have all succeeded for the same tag and the
  APT repository matches the release assets. When the APT repository didn't
  update, check the release reached a stable tag rather than waiting at its
  candidate, that the `apt-repository` environment secrets are present, and
  that Pages publishes from GitHub Actions.
- The release workflows publish straight to the tagged GitHub Release and
  delete stale `untagged-*` drafts for the same tag first. If one is left
  behind, delete that draft by its ID, never the published release.
- Release Drafter keeps a draft only while `scripts/next-release.sh` finds
  release-bearing commits queued. Otherwise it deletes its own drafts (their
  body has `## Included Changes`) and leaves hand-written drafts alone.
- The checked-in `debian/changelog` must track the latest stable package
  version present on `main`. Automated release runs update it with
  `scripts/update-debian-changelog.sh` on a `chore(release): update Debian
  changelog for vX.Y.Z` commit before tagging, then wait for the changelog
  commit to pass `Build and Validate`.
- Because automated release candidates and their matching stable releases point
  at the same commit, the source changelog records the stable Debian version
  such as `1.2.3-1`; release artifact jobs may still rewrite the build-local
  changelog to `1.2.3~rc.N-1` through `scripts/prepare-debian-changelog.sh`
  when building RC packages.
- Release-note formatting is driven by `.github/release-drafter.yml`, the
  repository label catalog in `.github/repository-labels.json`, and the
  `Release Drafter` workflow. Keep those aligned when labels, categories, or
  version-bump expectations change.
- Keep `.github/release-drafter.yml` aligned with `scripts/next-release.sh`.
  Labels such as `documentation`, `ci`, and `maintenance` may still appear in
  grouped release notes, but they must not request a version bump on their own.
- `Makefile` is the source of truth for local build targets and build metadata
  wiring. Keep new local build or validation steps there when they are intended
  for contributors.
- Routine local builds should use Go's default cache locations. Do not add a
  repo-root `.cache/` workflow back to the top-level `Makefile` unless there is
  a specific CI or packaging need.
- Keep the binary name `blackhole-threats` unless the repository, Debian
  package, container image, service name, and documentation are all updated in
  the same change.
- Debian package installs should remain conventional and documented. If install
  paths change, update the packaging metadata, the README Debian section and
  the site's Debian package and Files and paths pages in the same change.
- Current Debian paths are:
  - `/usr/sbin/blackhole-threats`
  - `/etc/blackhole-threats.yaml`
  - `/etc/default/blackhole-threats`
  - `/usr/share/man/man8/blackhole-threats.8.gz`
  - `/usr/share/doc/blackhole-threats/examples/blackhole-threats.yaml`
- The Debian package and the GitHub Pages APT repository are both first-party
  deliverables. Do not treat Debian packaging as secondary or optional.
- The GitHub Pages root is both the human-facing docs site and the machine-
  readable APT repository root. Keep the site compatible with static hosting
  and do not break the `dists/`, `pool/`, or key download paths.
- Website-only GitHub Pages refreshes from `main` should reuse the latest
  published repository snapshot rather than forcing a new release tag or
  rebuilding unsigned repository metadata.
- Deploy Pages Site pushes `pages-snapshot` only over the commit it restored
  (`scripts/push-pages-snapshot.sh`, `--force-with-lease`). If an APT publish
  moved the branch meanwhile, the newer snapshot's repository, keyring files
  and metadata replace the run's own before it pushes again, and its deploy job
  stands down when the branch has moved past what it pushed. A plain force push
  there put v1.2.1's repository back to v1.2.0 on 23 December 2026.
- Both Pages workflows write the stable release's tag and the archive key's
  fingerprint to a JSON file, pass it to the build in `SITE_METADATA_FILE` and
  publish it as `website-metadata.json`. Publish Signed Debian Repository takes
  them from the tag it publishes and the key it signed with, Deploy Pages Site
  from the restored APT snapshot. Local and pull request builds fall back to
  the newest local tag and leave the fingerprint out.
- When a new line's first release (`vX.Y.0`) publishes, Release Assets finds
  the outgoing line's last commit with `scripts/docs-archive-commit.sh` (the
  same `feat:` and breaking-change rules as `next-release.sh`), builds it with
  `SITE_ARCHIVE` set and attaches `blackhole-threats-docs-<line>.tar.gz` to
  that line's last release. A failed archive doesn't fail the release, which
  the release automation waits on: the job says so in its summary and the line
  stays unpublished. v1.1 is the first archived line; a line older than the
  Starlight site is skipped.
- Both Pages workflows unpack every archive with
  `scripts/download-docs-archives.sh` before `make website-check` and list the
  lines in `versions.json` at the root, which archived lines read when they
  load. Publish Signed Debian Repository takes the script from its own commit,
  since a republish checks out an older tag, and carries on without the
  archives if it fails. Deploy Pages Site runs after it and after stable
  Release Assets runs, so whichever finishes last publishes a new archive.
- To rebuild a lost archive, build the commit the script prints with the line
  set, upload it, then run Deploy Pages Site. Without `SITE_METADATA_FILE` the
  pages leave out the APT fingerprint; the docs-archive job in
  `release-assets.yml` shows how it writes that file:
  ```bash
  git checkout "$(bash scripts/docs-archive-commit.sh v1.1.7 v1.2.0)"
  SITE_ARCHIVE=v1.1 make website-build
  SITE_ARCHIVE=v1.1 make website-check
  tar -C website/dist -czf blackhole-threats-docs-v1.1.tar.gz .
  gh release upload v1.1.7 blackhole-threats-docs-v1.1.tar.gz --clobber
  ```
- Documentation-only, README-only, architecture-only, website-only, and
  Pages-only changes are non-release-bearing: they never start a release on
  their own, and they refresh the GitHub Pages site from `main`.
- `scripts/build-apt-repository.sh` is expected to keep publishing both binary
  and source package indexes. Do not regress `deb-src` support.
- Keep Debian changelog entries factual, operator-facing, and suitable for an
  actual package archive; avoid speculative or placeholder wording.
- Keep `debian/control`, `debian/rules`, service files, defaults, and the README
  aligned whenever packaging behavior changes.

## Container Rules

- GHCR is the canonical published registry for this repository's container image.
- Keep the published image reference aligned with `ghcr.io/netspeedy/blackhole-threats`
  unless the repository owner or publishing design changes intentionally.
- Keep the Docker builder and runtime bases aligned with the supported Debian
  release line used by the repo.
- The image has no init or supervisor: `ENTRYPOINT` is the entrypoint script,
  which writes the placeholder config if needed and `exec`s the daemon, so the
  daemon is PID 1 and `docker kill --signal=SIGUSR1` refreshes it while
  `docker stop` shuts it down cleanly. It used to run under s6-overlay's
  `/init`, where SIGUSR1 reached s6-svscan and stopped the whole container.
  Don't put an init back in front of the daemon unless it forwards SIGUSR1 and
  SIGHUP, and keep the signal checks in the container workflow's smoke test.
  The scheduled refresh workflow only refreshes the Go build image pin.
- Container bootstrap behavior should continue to create or expose the sample
  config through `/config` as documented and smoke-tested by CI.
- Keep container platform coverage at `linux/amd64` and `linux/arm64` unless the
  workflows and README are updated together.
- The image carries the full OCI label set. The Dockerfile sets title,
  description, vendor, licences, source and url (the Pages site), and the
  workflow passes only version, revision and created, as build arguments. Don't
  hand `docker/metadata-action`'s labels to the build again: they override the
  Dockerfile's with the GitHub repository's description and URL. Before pushing,
  Container Image builds the image once for the runner and copies its
  `org.opencontainers.image.*` labels into `index:` and `manifest:` annotations,
  so the index and each platform's manifest carry the same set. After the push,
  `scripts/check-image.sh` inspects the image by digest and fails the run unless
  it lists `linux/amd64` and `linux/arm64`, every label is present and non-empty
  on both, version and revision are the release tag and its commit, and the
  index and manifest annotations match the labels. Automated Release Candidate
  waits on that run, and Promote Release Candidate runs the same check on the
  candidate's image, against the candidate's tag and commit, before it tags
  stable. When the candidate's image isn't published yet, it first waits for the
  candidate's Container Image run, so a promotion started as the candidate is
  tagged waits rather than fails. The publish job builds with the release tag as the version, so the
  label always matches the tag the image is pushed as. Both take the script from
  the workflow's own commit. Don't replay a tag older than v1.1.17: the check
  runs only after the push, so the replay rebuilds that release from its own
  Dockerfile, which has no vendor label, and retags it (`latest` too, for a
  stable tag) with fewer labels than its image has now before the run fails. The
  script is byte-identical to the copies in the other netspeedy image
  repositories; change them together.
- If container paths, labels, runtime user expectations, or startup behavior
  change, update `Dockerfile`, `packaging/container/`, the container workflow,
  the README container section and the site's Container page together.

## GitHub Actions & Public Repo Security

- Workflows that commit or tag do so as `netspeedy[bot]`
  (`372500979+netspeedy[bot]@users.noreply.github.com`), the netspeedy GitHub
  App, with a token each job mints from the App's key in the step before it's
  used; never as `github-actions[bot]`. Only the squash of a PR `GITHUB_TOKEN`
  opened lands as `github-actions[bot]`. `automated-only.sh` trusts both, and
  netspeedybot's, which older commits carry, so nobody uses the App's key by
  hand.
- Treat this as a public repository. Favor least privilege and assume workflow
  changes are security-sensitive.
- Pull requests should validate code and packaging, but should not gain access
  to signing or publish credentials.
- Docker Hub refuses GitHub's runners often enough to break CI, so every job
  that pulls from it (the `debian:trixie` package builds, and the image builds
  with their QEMU and BuildKit images) first runs "Use the Docker Hub mirror".
  The step points dockerd at `DOCKER_HUB_MIRROR` (mirror.gcr.io, in the
  workflow's `env`) and logs out of Docker Hub, and setup-buildx takes its
  `buildkitd-config` output so the image builds use the mirror too. Anything
  the mirror can't serve still comes from Docker Hub, and an empty
  `DOCKER_HUB_MIRROR` turns the step off. Copy the step unchanged into any new
  job that pulls from Docker Hub, ahead of QEMU and Buildx.
- Do not broaden workflow `permissions:` unless there is a clear operational
  need and the change is documented.
- Keep write permissions scoped to the specific publish jobs that need them.
- Container publishing is limited to trusted `v*` / `v*-rc.*` tags and
  explicit recovery dispatches; pull requests run validation-only container
  builds.
- Release publishing is limited to trusted `v*` / `v*-rc.*` tags.
- Signed APT repository publishing is limited to trusted stable `v*` tags.
- The separate docs-site Pages deploy may run from `main` pushes and after
  successful stable APT publication or stable Release Assets runs, but it must
  only republish the website on top of the latest published repository
  snapshot; do not turn those refreshes into unsigned APT repository rebuilds.
- The docs-archive job in Release Assets runs `npm ci` and the site build on an
  older commit with no token in that step's environment. Only the separate
  `publish-docs-archive` job has `contents: write`, to attach the archive to the
  release; keep it that way.
- Release and publish tags must point to commits already contained in `main`;
  keep that verification in place.
- Keep the scheduled toolchain/runtime refresh workflow branch-scoped and
  PR-based; it should update the root pins and open a reviewable pull request
  rather than pushing directly to `main`.
- Dependabot auto-merge should only act after `Build and Validate` succeeds for
  the PR head revision, and it should preserve the Dependabot pull request
  title as the squash commit subject so existing `deps:` / `container:` release
  automation still works after merge. Before it merges one, it runs
  `automated-only.sh --commit` on every commit the branch adds over `main`
  (`scripts/automated-pr.sh`), because a squash makes a person's commit on that
  branch the bot's; if any fails, the pull request is left for a person and the
  run's summary names the commit and why. The pin refresh is squashed too, and
  lands as `github-actions[bot]`'s because `GITHUB_TOKEN` opens it. Its commit
  is made through `github-commit.sh` (`scripts/open-automation-pr.sh`) with
  `GITHUB_TOKEN`, so GitHub signs it as `github-actions[bot]`'s and the check
  passes it.
  Anything else that needs a person (a pull request whose newest validation
  run for its head failed, timed out or was cancelled, with none passing or
  still going; a check that can't run because GitHub doesn't list or serve
  the commits or gives no verdict on one; a merge or approval GitHub refuses;
  or a run that fails) goes in the issue "The merge
  sweep needs attention", which the run's last step opens or adds to
  (`scripts/automated-pr-issue.sh`) and which closes itself once every pull
  request it names has merged, been closed or gone through a run cleanly.
- Dependabot version-update automation intentionally does not semver-filter PRs:
  patch, minor, and major updates are all eligible to merge after successful
  validation, and the repo keeps enough Dependabot PR capacity that a failing
  major update does not block fresh update proposals.
- Keep the APT signing material in the protected `apt-repository` GitHub Actions
  environment. Do not move archive-signing secrets to broad repository-level
  secrets.
- The APT signing key is `APT_SIGNING_KEY` in `apt-repository`,
  `4C2B3B18A18D54389A853DD8D07112EDB15BFA58`. Publish Signed Debian Repository
  pins it by fingerprint and won't sign without it. Its master copy is in
  netspeedy/ansible's Ansible Vault, which sets the Environment secret.
- Until 31 March 2027 Publish Signed Debian Repository also signs `Release` and
  `InRelease` with the old key, `C57826C05CD8943F7E3346A89DEBA2D2B18C8A1D`,
  from `APT_GPG_PRIVATE_KEY` and `APT_GPG_PASSPHRASE` in the same Environment,
  publishes both keys in the keyring, and checks each signature verifies on its
  own. The old key signs with its subkey, so that check matches the primary
  fingerprint, the last field of gpgv's `VALIDSIG`. The repository is only
  re-signed when that workflow runs, so a change to its signing reaches users
  with the next stable release or a dispatch from `main` with the current stable
  tag as `release_ref`. After 31 March 2027, merge the `ci/drop-old-apt-key`
  branch's pull request, dispatch the workflow the same way, and delete
  `APT_GPG_PRIVATE_KEY` and `APT_GPG_PASSPHRASE` from `apt-repository`.
  `APT_GPG_KEY_ID`, which nothing read, was deleted on 25 December 2026.
- Dependabot pull requests merge as soon as Build and Validate passes on their
  head. Refresh Build and Runtime Pins opens its pull request with
  `GITHUB_TOKEN`, so its `pull_request` workflows don't start; it dispatches
  Build and Validate and a validation-only Container Image run on its branch
  instead, and the daily 05:00 UTC Dependabot Merge sweep merges it once both
  have passed. Dispatch Dependabot Merge to sweep sooner. It only takes open,
  non-draft pull requests by `dependabot[bot]` or `github-actions[bot]`, and
  squash-merges them; it never turns on GitHub's auto-merge.
- After its merges, the daily Dependabot Merge run (or a dispatch) merges
  `main` into every Dependabot pull request that has fallen behind it
  (`scripts/refresh-stale.sh` and `scripts/refresh-from-main.sh`,
  byte-identical to cctx's and access's copies). Dependabot rebases only on a
  conflict, so a pull request that went red against an older `main` would
  never run its checks again. The merge goes through GitHub's merge API with
  the App's token, so GitHub signs it as netspeedy[bot]'s, the per-commit
  check accepts it, and its push starts Build and Validate and Container
  Image; `[dependabot skip]` in its message keeps Dependabot managing the
  branch. Those runs are netspeedy[bot]'s, so the merge job's
  `workflow_run` condition admits that actor alongside Dependabot and
  `github-actions[bot]`; the candidate step and `automated-pr.sh` still decide
  what merges.
- The pin refresh is titled `container:`, because everything it changes ships
  in the image, and the site's npm updates are titled `chore:`, because the
  site isn't in the package.
- Dependabot Merge merges with a token it mints from the App's key,
  `NETSPEEDY_APP_PRIVATE_KEY`, which the `release` Environment holds, so both
  its jobs take that Environment. `GITHUB_TOKEN`'s merges would start no push
  workflows, so `main` wouldn't be validated and nothing would release, and it
  can't merge pull requests that change `.github/workflows/`. If automated
  merges stop, check the key is still in the Environment.
- Release automation pushes the `debian/changelog` commit and the stable tag,
  and `Promote Release Candidate` the stable tag, with the App's token, whose
  key the `release` environment holds and only `main` and `v*` tags can use.
  Both fail without it, because a commit or tag pushed with `GITHUB_TOKEN`
  starts no workflows. Each release token is minted with contents and
  workflows write only; don't widen it.
- If you change workflow behavior, update the matching rules in this section
  and in Versioning, Release, and Packaging Rules in the same change, and the
  README's APT repository or contributing sections when what users see
  changes.
- Build and Validate and Container Image skip jobs for changes confined to
  `website/`, `docs/`, `assets/`, `LICENSE` and root Markdown. Build and
  Validate still runs Quality when the site changes, because the Go tests read
  its CLI reference page, and still concludes green, so the merge and release
  workflows treat the change as validated. On `main` it compares with the last
  commit it passed on, not the previous push, so a cancelled run can't let
  code through untested. Manual dispatches run everything. If the binary, the
  Debian package, the APT layout or the image ever read a file under one of
  those paths, take it off the list in both workflows.
- CI sets up the newest Node 22 release (`check-latest`), since a runner's
  cached Node can be older than Astro's minimum, which is `engines` in
  `website/package.json`.

## Testing Guidelines

- Minimum validation before opening or updating a PR that changes Go code:
  ```bash
  make fmt-check
  make vet
  make test
  make build
  ```
- If you change container behavior, also run:
  ```bash
  make docker-build
  ```
- If you change Debian packaging, install paths, service files, or release
  packaging, also run:
  ```bash
  make package
  ```
- If you change `website/` or GitHub Pages publishing behavior, run
  `make website-build`, `make website-check` and `make website-test`, and look
  at `make website-capture` output for layout changes.
- If you change `scripts/build-apt-repository.sh`, also run:
  ```bash
  bash -n scripts/build-apt-repository.sh
  ```
- Prefer targeted validation that matches the files changed, but do not skip the
  relevant packaging or publish-path checks when release behavior is affected.

## Commit & Pull Request Guidelines

- Do not create commits unless the user explicitly asks for a commit in the
  current turn after reviewing the changes.
- Keep changes focused by concern: runtime logic, packaging, container, docs,
  and workflow hardening should be split when practical.
- Split commits by concern when that makes review or future history clearer.
  Do not combine unrelated cleanup, docs, workflow, and runtime changes into a
  single commit when they can be separated cleanly.
- Commits intended for `main` should follow a conventional format such as
  `feat: ...`, `fix: ...`, `docs: ...`, `ci: ...`, or `container: ...`.
- Write a meaningful commit body whenever the change affects operators,
  packaging, release behavior, or security posture. Automated versioning still
  reads commit history, and the fallback release-note path uses commit bodies
  when a change lands on `main` without a pull request.
- Automated version bumps treat `feat` as minor, `fix`/`perf`/`revert`/
  `container`/`build`/`deps`/`packaging` as patch, and `BREAKING CHANGE:` or
  `type!:` as major. `docs`, `ci`, `chore`, `test`, and `refactor` do not cut a
  release by default unless they are intentionally expressed with a
  release-bearing type.
- Pull request labels drive the polished GitHub release notes. Prefer the
  correct release-note label even when the autolabeler would infer it, and fix
  labels before merge rather than relying on the direct-commit fallback.
- Pull request titles and bodies should read like standard maintainer-authored
  communication. Do not mention `AGENTS.md`, prompts, AI assistance, agent
  workflow, or other internal instruction sources in PR content; state the
  rationale, release impact, and validation directly.
- If you choose a subject prefix, prefer clear conventional-style prefixes.
  Existing repo automation already uses `chore`, `ci`, `deps`, and `container`.
- If distinct changes should remain separate in `main`, use separate PRs;
  squash is the only merge method.
- Treat `main` as release-candidate-ready: after `Build and Validate` passes
  for a push to `main`, the release workflow can automatically create the next
  `v*-rc.*` tag from merged commit history and run the prerelease publish path.
  Do not merge partial work to `main` that should not become a published
  prerelease.
- Docs-only, README-only, website-only, or CI-only site updates should
  use the normal `main` push path and the Pages-site deploy workflow; do not
  cut a release tag just to refresh the public website.
- Do not hand-push routine `v*` or `v*-rc.*` tags. Automated tagging from
  `main` is the normal path. Promote a person's change with the
  `Promote Release Candidate` workflow, never with a hand-pushed tag.
- Pull requests should explain:
  - the operational reason for the change
  - any routing, packaging, or upgrade impact
  - the exact validation performed
  - any documentation updates included
- Do not bundle unrelated workflow, packaging, and runtime refactors into one
  PR without a good reason.

## Documentation Sync

- Keep `README.md` aligned with the actual operator workflow. If install,
  release, container, or repository behavior changes, update the relevant README
  sections in the same change.
- Keep the package ownership bullets in this file aligned with the real
  package/module boundaries when code ownership moves, and the site's How it
  works pages aligned with the runtime behaviour.
- If the configuration schema or operator defaults change, update
  `examples/blackhole-threats.yaml`, the matching README configuration text
  and the site's Configuration and Config keys pages in the same change.
- If Debian-installed paths or service behavior change, update the README Debian
  package section and the site's Debian package and Files and paths pages.
- If APT publication, signing, or Pages behavior changes, update the README APT
  repository section.
- If the `make website-*` targets or the site's build inputs change, update
  `website/README.md`. If the site's build inputs or the workflows that publish
  it change, update the Pages and docs-archive rules in Versioning, Release,
  and Packaging Rules.
- If workflow names, publish conditions, or security posture change, update
  Versioning, Release, and Packaging Rules and GitHub Actions & Public Repo
  Security in this file, and the README contributing section.
- If contribution, conduct, security, support, governance, roadmap, funding, or
  impact expectations change, update the matching root project-health file and
  the README open-source support section in the same change.

## Agent Behaviour & Task Scope

These rules apply specifically to AI coding agents working in this repository.

- Always read this file first before starting a task.
- After creating or updating a PR branch and pushing it, switch the local
  checkout back to `main` unless the user explicitly asks to stay on the
  feature branch.
- Prefer targeted changes over wide refactors.
- Do not move `go.mod`, `go.sum`, `Makefile`, `Dockerfile`, or the `debian/`
  directory without an explicit task that requires it.
- Do not weaken release, signing, or public-repo safety checks just to make CI
  simpler.
- Use subagents when it materially speeds up parallel-safe exploration or
  validation, but keep the immediate blocking implementation path in the main
  agent.
- When changing release or packaging behavior, inspect the matching workflow
  files rather than assuming the README is sufficient.
- When changing runtime behavior, inspect the relevant code under `cmd/` and
  `internal/` before editing docs.
- Do not introduce new third-party services, registries, or release channels
  without reflecting that in workflows, docs, and packaging.
- Leave the worktree ready for user review; do not create a commit unless asked.

## Exploration Checklist

Before making non-trivial changes, an agent should:

1. Read `README.md` and the site's How it works pages
   (`website/src/content/docs/how-it-works/`) for the current operator-facing
   conventions.
2. Review `Makefile` before inventing new local build or test commands.
3. Review the relevant files under `.github/workflows/` before changing release,
   packaging, or publish behavior.
4. Review `debian/` before changing install paths, service behavior, or Debian
   metadata.
5. Review `packaging/container/` and `Dockerfile` together before changing
   container startup or filesystem layout.

## Self-Maintenance

- Keep this file current.
- If a repo convention changes, update this file in the same change.
- If a recurring misunderstanding is corrected during a task, document the
  corrected rule here.
- Do not remove an outdated rule without replacing it with the new repo truth.
