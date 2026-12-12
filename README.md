# ping-forever

A tiny watchdog daemon: pings a target once per cycle, forever, and
runs a hook command on every failed cycle — so a repair step can keep
retrying until the target answers again.

Single static binary, no runtime dependency beyond the system `ping`
on `PATH`.

## Behavior contract

Each cycle runs one `ping` invocation (`-c 1` / `-n 1`), classifies the
result, then sleeps for `-i` seconds before repeating:

| Outcome | Line printed | Hook |
|---------|--------------|------|
| Reply received | `OK - <target> rtt=<x>ms` (or without `rtt=` when the output carries no parseable figure) | — |
| Reply received after a previous failure | `RECOVERED - <target> rtt=<x>ms` | — |
| No reply (exit 1) | `TIMEOUT - <first lines of ping output>` | runs |
| Other failure (exit 2 / spawn error) | `ERROR - <first lines of ping output>` | runs |

Classification is exit-code primary and locale-independent
(`0` = replied, `1` = no reply, `2` = error); ping output text is only
consulted as a fallback for unusual exit codes. The in-tool watchdog
never fires before ping's own deadline: the `-t` value is passed to
ping at its native precision (`-W` whole seconds, ceiling, on Unix;
`-w` milliseconds on Windows) and the watchdog waits that long plus a
one-second grace, so it only kills a ping that hangs past its own
deadline. Without `-t`, ping runs with its own defaults under a 30 s
watchdog.

### Hook

On every failed cycle the `-H` command runs (level-triggered — a
repair hook re-runs until pings recover, and a late IP change gets a
fresh repair on the next cycle). The hook receives a JSON context on
stdin:

```json
{"timestamp":"2026-01-01T00:00:00.000000000Z","target":"example.com","reason":"timeout","details":"first lines of ping output"}
```

The hook argv comes from splitting `-H` on spaces; a watchdog kills it
after 60 s. Its stdout/stderr are echoed; its exit code is reported.
While the host is down the hook re-fires once per failed cycle; give
`-R <seconds>` to space re-fires out (e.g. `-R 60` = at most one hook
run per minute during an outage).

Graceful shutdown: `SIGINT`/`SIGTERM` stop the loop ("Interrupted,
exiting"); an in-flight hook run is allowed to finish first.

## Usage

```
ping-forever [flags] <target>
```

| Flag | Meaning | Default |
|------|---------|---------|
| `-t <ms>` | ping timeout in milliseconds (`-W` ceiling on Unix, `-w` exact on Windows) | ping's own default, 30 s watchdog |
| `-i <s>` | seconds between cycles; also passed to Unix ping | `1` for the loop when unset |
| `-H <command>` | hook command, space-split | none |
| `-R <s>` | minimum seconds between hook runs while down | `0` (every failed cycle) |
| `-4` / `-6` | force IPv4 / IPv6 (both = let the system decide) | unspecified |
| `<target>` | hostname or IP to ping (exactly one) | required |

Examples:

```
ping-forever -t 500 -i 5 example.com
ping-forever -t 15000 -i 5 -H /usr/local/bin/ping-repair example.com
ping-forever -t 15000 -i 5 -R 60 -H /usr/local/bin/ping-repair example.com
```

## Build

```
go build ./cmd/ping-forever
```

Cross-compilation works with plain Go tooling (e.g.
`GOOS=windows go build ./cmd/ping-forever`). The tool itself needs no
privileges; the system `ping` does its own work.

## License

Apache-2.0 — see [LICENSE](LICENSE).

---

**This project is written by AI under human review**; commits are
authored as `ai-flaregitee`.
