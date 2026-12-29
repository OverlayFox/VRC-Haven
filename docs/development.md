# Development

## Debugging

**Logs:** set `LOG_LEVEL` to `trace`, `debug`, `info`, `warn` or `error`, and `LOG_FORMAT=json` for JSON lines. Lines carry `node` and `component`, and lines about one player carry `viewer_id`, so you can search for that ID to follow its whole session.

**Live state:** turn on the [dashboard](getting-started.md#dashboard), or read `/api/status` while you reproduce a problem.

**Redirection:** set `HLS_REDIRECTION_TESTING=true` on the flagship to send every player to the escort that has been connected the longest, wherever they are. While no escort is connected, the playlist fails with a `503` that says so. While OBS is not streaming, players are still redirected and the escort answers `No stream`. The flagship also accepts escorts without a known location in this mode, so an escort can run on the same machine or in your LAN. Set `HAVEN_PUBLIC_ADDRESS` on that escort to an address your player can reach, such as `127.0.0.1` or its LAN IP, otherwise it advertises your public IP. On the same machine it also needs its own `HLS_PORT` and `SRT_PORT`.

**Profiling:** set `PROFILER_ADDRESS=localhost` and `PROFILER_PORT=6060`, then use the `make` commands below. Keep this off public interfaces, because profiles expose stack traces and memory contents. The commands use the heap profile unless you pick another with `PPROF_PROFILE=allocs`, `goroutine`, `profile` (30s CPU) and so on.

| Command              | What it does                                                   |
| -------------------- | -------------------------------------------------------------- |
| `make pprof-web`     | Opens the live profile in your browser                         |
| `make pprof-capture` | Saves a timestamped snapshot to `.pprof`                       |
| `make pprof-diff`    | Shows what changed between the two newest snapshots            |
