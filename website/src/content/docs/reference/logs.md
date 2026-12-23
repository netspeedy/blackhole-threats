---
title: Log messages
description: The log formats and every message blackhole-threats writes, with its level and fields.
---

blackhole-threats writes one line per event. Information and debug lines go to standard output,
warnings and errors to standard error. Under systemd both go to the journal, and in the container
to `docker logs`.

:::note[The default changed in 1.2.0]
Before 1.2.0 the daemon wrote logfmt (`time=... level=info msg="..."`) by default. If something of
yours parses that, add `-log-format logfmt` to keep the shape, or move it to `-log-format json`.
The messages and field names changed in the same release in every format, so check what you match
against the tables on this page; [Messages before 1.2.0](#messages-before-120) maps the old ones
to the new.
:::

## Formats

The default, `-log-format console`, writes the time in UTC, the level, the part of the daemon the
line comes from, a short message, then the fields:

```text
2026-12-21T17:43:07Z INFO  refresh    Refresh finished | result=success feeds=1 prefixes=3 added=3 removed=0 duration=3ms
```

The level is `DEBUG`, `INFO`, `WARN` or `ERROR`, and the component is `server`, `config`, `feed`,
`refresh` or `gobgp`, or `entrypoint` in the container. Both are padded so the columns line up.
The fields follow ` | ` as `key=value` pairs. A value is quoted only when it holds a space, a
quote or `=`, with `"` and `\` escaped inside. Durations are written like `850ms`, `39s`, `5m29s`
or `2h`, and times in RFC 3339 UTC. When a value runs over several lines, every line starts with
the time, level and component.

Under systemd the daemon sees that it's writing to the journal, leaves its own time out, since the
journal keeps one, and gives each line its priority, so `journalctl -u blackhole-threats -p
warning` lists only warnings and errors. `journalctl` shows each line from the level onwards.

`-log-format json` writes one JSON object per line: `time`, `level`, `component` and `msg`, then
the fields in the same order, with numbers as numbers:

```json
{"time":"2026-12-21T17:39:42Z","level":"INFO","component":"refresh","msg":"Refresh finished","result":"success","feeds":2,"failed_feeds":1,"prefixes":3,"added":3,"removed":0,"duration":"0ms"}
```

`-log-format logfmt` writes `time`, `level` and `msg`, then every field, `component` included, in
alphabetical order. Its levels are `debug`, `info`, `warning`, `error` and `fatal`:

```text
time=2026-12-21T17:39:43Z level=info msg="Refresh finished" added=3 component=refresh duration=1ms failed_feeds=1 feeds=2 prefixes=3 removed=0 result=success
```

In the journal, JSON and logfmt lines keep their own time and get their priority the same way, so
`-p warning` works with them too. Without `-log-format`, the `LOG_FORMAT` environment variable
picks the format. A format the daemon doesn't know logs `Log format unknown` as a warning, with
`log_format`, and carries on in the console format.

## Startup

The daemon starts with a headline naming its release, then the settings it runs with, starting
with the exact build:

```text
2026-12-21T17:44:54Z INFO  server     blackhole-threats 1.2.0 started
2026-12-21T17:44:54Z INFO  server       Build:         v1.2.0-rc.1 (bc0da6a)
2026-12-21T17:44:54Z INFO  server       Config:        lab.yaml
2026-12-21T17:44:54Z INFO  server       Feeds:         1
2026-12-21T17:44:54Z INFO  server       Refresh:       every 2h
2026-12-21T17:44:54Z INFO  server       Local AS:      64520
2026-12-21T17:44:54Z INFO  server       Router ID:     198.51.100.10
2026-12-21T17:44:54Z INFO  server       Peers:         198.51.100.1
2026-12-21T17:44:54Z INFO  server       Community:     64520:666 for feeds without their own
2026-12-21T17:44:54Z INFO  server       Min IPv4:      /8
2026-12-21T17:44:54Z INFO  server       Min IPv6:      /16
2026-12-21T17:44:54Z INFO  server       Built:         2026-12-21T17:44:52Z
2026-12-21T17:44:54Z INFO  server       Go:            go1.27.5 darwin/arm64
```

It's one event, so JSON writes it as one object, with the settings as `build`, `config`, `feeds`,
`refresh`, `local_as`, `router_id`, `peers` (a list), `default_community`,
`min_ipv4_prefix_length`, `min_ipv6_prefix_length`, `built` and `go`. `Feeds` counts
the feeds in the file and the `-feed` flags together, and says how many came from `-feed`.
`Community` is the default for feeds without one, `<local ASN>:666`, or `none` when the local ASN
is above 65535 and every feed has its own. `Min IPv4` and `Min IPv6` are the limits in force,
from the config's `limits` section or the defaults of 8 and 16.

With `-once` the daemon logs a single `Run started` line instead, with `version`, `commit`,
`config`, `feeds`, `peers` (how many), `local_as`, `router_id`, `default_community`,
`min_ipv4_prefix_length` and `min_ipv6_prefix_length`.

The headline names the release, such as `1.2.3`, without a candidate's `-rc.1`. `Build` is the
version exactly as it was stamped, then the commit when the binary knows it; a build from the
Debian source package is stamped with its upstream version, such as `1.2.3~rc.1`, and no commit. In
`Run started`, `version` is the release the binary was built from, candidate included, so
`1.2.3-rc.1`, or a Debian build's `1.2.3~rc.1`, shows as `1.2.3-rc.1`. A build that isn't from a
release logs the version it was built with, or its commit. `-version` prints the version exactly
as it was stamped.

## Each refresh

| Message | Component | Level | Fields |
| --- | --- | --- | --- |
| `Refresh requested` | refresh | INFO | `signal` |
| `Short prefix dropped` | feed | WARN | `feed`, `prefix`, `min_prefix_length` |
| `Feed read` | feed | INFO | `feed`, `prefixes`, `dropped` |
| `Feed failed` | feed | WARN | `feed`, `error` |
| `Community prepared` | refresh | INFO | `community`, `feeds`, `read`, `dropped`, `prefixes` |
| `Previous routes kept` | refresh | WARN | `community`, `feeds`, `failed`, `prefixes` |
| `All feeds failed` | refresh | ERROR | `feeds`, `error` |
| `Route update failed` | refresh | ERROR | `error` |
| `Refresh finished` | refresh | INFO | `result`, `feeds`, `failed_feeds`, `prefixes`, `added`, `removed`, `duration` |

`Refresh requested` comes before a refresh that a signal started, with `signal=SIGUSR1` or
`signal=SIGHUP`. Each feed logs either `Feed read` or `Feed failed`, and each community then logs
either `Community prepared` or `Previous routes kept`. When every feed failed, `All feeds failed`
follows. Every refresh ends with one `Refresh finished`.

`Short prefix dropped` comes before a feed's `Feed read`, once for each prefix shorter than the
limit for its family, with the limit as `min_prefix_length`. The same message is the backstop
after summarising, with `feeds`, the community's feeds, in place of `feed`; summarising stops at
the limits, so you shouldn't see that one.

- `feed` is the feed's path or URL. In a URL, the password and the value of every query-string
  parameter are replaced by `xxxxx`, keeping the parameter names, so a key in the URL never
  reaches the log. The same goes for a URL quoted in an error, here or in a config error.
- On `Feed read`, `prefixes` is the number taken from the feed and `dropped` how many of them
  were shorter than the limits and left out.
- On `Community prepared`, `read` and `dropped` are the same counts for all of the community's
  feeds together, and `prefixes` is how many routes the community comes to after summarising.
- `Feed failed`'s `error` is why: a file or HTTP error, a status other than 200, a line over
  1 MiB, JSON that doesn't parse, or `no prefixes in feed:` followed by what was read instead,
  such as `the response was empty`.
- On `Previous routes kept`, `failed` is how many of the community's feeds failed, and `prefixes`
  how many routes it kept from the previous refresh.
- On `Refresh finished`, `result` is `success`, `failed` after `All feeds failed` or `Route update
  failed`, or `stopped` when the daemon was asked to stop during the refresh. A refresh in which
  some but not all feeds failed still succeeds, because their communities keep their routes;
  `failed_feeds` says how many, and is left out when none did. When every feed failed, every
  community still keeps its routes, but the refresh has failed. `prefixes` is the number of routes
  announced afterwards, and is left out after `Route update failed`. `added` and `removed` count
  the routes announced and withdrawn; a route whose communities changed is counted in both.

`Route update failed` means GoBGP refused a route while the daemon was withdrawing or announcing.
The daemon logs `Refresh finished` with `result=failed`, stops the BGP server and exits with code
1.

## While it runs

Every hour the daemon logs `Status`, so a quiet log still shows it's alive:

```text
2026-12-21T17:39:57Z INFO  server     Status | state=serving peers=0/1 prefixes=1 last_refresh=2026-12-21T17:39:56Z next_refresh=2026-12-21T19:39:56Z
```

`peers` is how many neighbors have an established session out of how many are configured (this
one is from a lab with no router to talk to),
`prefixes` the routes announced, and `last_refresh` and `next_refresh` when the last refresh
finished and when the next is due. If the peer list can't be read, `Peer list failed` comes first
as a warning, with `error`. `-once` doesn't log `Status`.

Lines from the embedded GoBGP server have the component `gobgp` and GoBGP's own messages and
fields, with the field names lower-cased, such as `Add a peer configuration | key=198.51.100.1
topic=Peer`. `Peer Up` and `Peer Down` name the neighbor in `key`. GoBGP's own levels map onto
these: its fatal and panic lines are `ERROR`, and its trace lines `DEBUG`.

## Stopping

| Message | Component | Level | Fields |
| --- | --- | --- | --- |
| `Stopping` | server | INFO | `signal`, when there is one |
| `Stopped` | server | INFO | |
| `BGP server stop failed` | server | WARN | `error` |

`Stopping` follows `SIGINT` or `SIGTERM`, with `signal=SIGINT` or `signal=SIGTERM`, and comes
without a signal when a `-once` run has finished its refresh. `BGP server stop failed` takes the
place of `Stopped`.

## Errors that stop it

Each of these is the last line before the daemon exits with code 1.

| Message | Component | Fields | Cause |
| --- | --- | --- | --- |
| `Log level invalid` | config | `log_level`, `error` | `-log-level` isn't a level |
| `Config load failed` | config | `path`, `error` | The file can't be read or decoded, has an unknown key, a bad community or a bad neighbor port |
| `Config invalid` | config | `path`, `error` | The ASN is 0, the router ID isn't IPv4, a limit is out of range, or a feed in the file is invalid or, with a 4-byte local ASN, has no community |
| `Feed config invalid` | config | `error` | A `-feed` value is invalid, or the local ASN is a 4-byte one, which leaves `-feed` without a community |
| `Refresh rate invalid` | config | `refresh_rate` | `-refresh-rate` is 0 or negative |
| `BGP server start failed` | server | `error` | GoBGP couldn't start with the `gobgp` block |

GoBGP can also stop the daemon with an `ERROR` line of its own, from the `gobgp` component, for
example when it can't listen on its port.

## Container entrypoint

The container's entrypoint logs these before the daemon starts. They follow `LOG_FORMAT` and the
journal the same way the daemon does, but not `-log-format`, which only the daemon reads.

| Message | Component | Level | Fields |
| --- | --- | --- | --- |
| `Config missing` | entrypoint | INFO | `path` |
| `Default config written` | entrypoint | INFO | `path` |
| `Config missing` | entrypoint | ERROR | `path` |

At `INFO`, `Config missing` means the entrypoint is about to write the placeholder config to the
default path, and `Default config written` follows. At `ERROR` the config is missing from a path
you set with `BLACKHOLE_THREATS_CONF`, and the container exits with code 1.

## Messages before 1.2.0

| Before 1.2.0 | Now |
| --- | --- |
| `Starting blackhole-threats`, `Loaded runtime configuration`, `Started blackhole-threats` | The start-up block, or `Run started` with `-once` |
| `Refresh signal received` | `Refresh requested` |
| `Parsed threat feed` | `Feed read` |
| `Failed to read threat feed` (error) | `Feed failed` (warning), then `All feeds failed` (error) when every feed failed |
| `Dropped prefix shorter than the minimum length` | `Short prefix dropped` |
| `Prepared community routes` | `Community prepared` |
| `Keeping previous community routes after feed errors` | `Previous routes kept` |
| `Refresh completed` | `Refresh finished` |
| `Route sync failed` | `Route update failed`, then `Refresh finished` with `result=failed` |
| `Shutdown requested` | `Stopping` |
| `Completed single refresh cycle` | `Stopping`, with no signal |
| `Stopped blackhole-threats` | `Stopped` |
| `Failed to stop BGP server cleanly` | `BGP server stop failed` |
| `Invalid log format` (fatal) | `Log format unknown` (warning, and the daemon carries on) |
| `Invalid log level`, `Failed to load configuration`, `Invalid configuration`, `Invalid feed configuration`, `Refresh timer must be greater than zero`, `Failed to start BGP server` | `Log level invalid`, `Config load failed`, `Config invalid`, `Feed config invalid`, `Refresh rate invalid`, `BGP server start failed` |
| `Creating default configuration file`, `Created default configuration file`, `Configuration file not found` | `Config missing`, `Default config written`, `Config missing` (error) |

The fields were renamed too: `source` is now `feed`, `prefixes_read` is `prefixes` on a feed and
`read` on a community, `prefixes_dropped` is `dropped`, `prefixes_summarized` is `prefixes`,
`feed_count` is `feeds`, `failed_feed_count` is `failed`, `carried_forward` is `prefixes`,
`announced` is `added`, `withdrawn` is `removed`, `active_routes` is `prefixes`, `duration_ms` is
`duration` with its unit, and `tag_version` is `version`, without the `v`. `failed_feeds` on the
old warning listed the feeds; each one now has its own `Feed failed`. Signals are named
`SIGUSR1`, `SIGHUP`, `SIGINT` and `SIGTERM`.
