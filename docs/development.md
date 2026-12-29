# Development

## Debugging

**Logs:** set `LOG_LEVEL` to `trace`, `debug`, `info`, `warn` or `error`, and `LOG_FORMAT=json` for JSON lines. Lines carry `node` and `component`, and lines about one player carry `viewer_id`, so you can search for that ID to follow its whole session.

**Live state:** turn on the [dashboard](getting-started.md#dashboard), or read `/api/status` while you reproduce a problem.

**Profiling:** set `PROFILER_ADDRESS=localhost` and `PROFILER_PORT=6060`, then use the `make` commands below. Keep this off public interfaces, because profiles expose stack traces and memory contents. The commands use the heap profile unless you pick another with `PPROF_PROFILE=allocs`, `goroutine`, `profile` (30s CPU) and so on.

| Command              | What it does                                                   |
| -------------------- | -------------------------------------------------------------- |
| `make pprof-web`     | Opens the live profile in your browser                         |
| `make pprof-capture` | Saves a timestamped snapshot to `.pprof`                       |
| `make pprof-diff`    | Shows what changed between the two newest snapshots            |
