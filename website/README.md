# blackhole-threats website

This folder is the source of the blackhole-threats documentation site,
<https://netspeedy.github.io/blackhole-threats/>, built with Astro and Starlight. The pages
are Markdown and MDX in `src/content/docs`, and some of them use components that only render on
the site, so read the docs there rather than here. The files in the repository's
[`docs/`](../docs/) folder are pointers to the site.

The components and styles are the same in every netspeedy docs site and use the `ns-` prefix;
s3ctl's site is the standard they follow. What's particular to blackhole-threats, such as its
name, description, links and footer columns, is in `src/lib/site.ts`. The sidebar groups, their
colours and icons, and which header tab shows which group are defined in `src/lib/sections.ts`
and matched to the sidebar in `astro.config.mjs` by label.

## Working on it

You need Node 22, at least the version `engines` in `package.json` asks for. Run these from the
repository root:

```bash
make website-install   # npm ci, from package-lock.json
make website-dev       # local server with live reload
make website-build     # production build into website/dist/
make website-check     # every page, the search index, icons, share card and internal links
make website-test      # theme, header, tabs, version menu and an archived line in headless Chrome
make website-capture   # desktop and phone screenshots in both themes into website/.captures/
```

`make website-check` reads `website/dist`, so it always runs after the build. `make
website-test` builds its own copies into `website/.test/`. Search only works in a build, because
Pagefind indexes the finished pages, and the first capture downloads the Chrome build Puppeteer
pins.

`public/og-image.png`, `public/og-image.svg`, the favicons, the Apple touch icon and
`src/assets/mark.svg` are generated along with the README banner, so don't edit them by hand.

## Writing pages

Only the latest release line's pages live here, and older lines are served under their own path,
such as `/blackhole-threats/v1.1/`. Never copy pages into per-version folders, and keep page
links root-relative (`/blackhole-threats/...`) so the older lines' builds can rewrite them.

The signed APT repository shares the site's root but isn't part of the build, so link to its
files (`dists/`, `pool/` and the keyring) with absolute URLs. `make website-check` only follows
links into the build.
