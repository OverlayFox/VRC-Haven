# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- [#75](https://github.com/OverlayFox/VRC-Haven/issues/75) - the flagship now disconnects a publisher that sends anything other than H.264 and AAC, or a keyframe interval longer than 1s for 5 seconds, and logs the reason.
- [#75](https://github.com/OverlayFox/VRC-Haven/issues/75) - after such a disconnect, a connection attempt within 5 seconds is rejected once with SRT code 1415 (unsupported media).
- [#75](https://github.com/OverlayFox/VRC-Haven/issues/75) - the dashboard now shows why a stream was disconnected, until a stream has run for 15 seconds without a problem.
- [#168](https://github.com/OverlayFox/VRC-Haven/issues/168) - added a test coverage badge to the README and `make coverage`.

### Changed

- [#75](https://github.com/OverlayFox/VRC-Haven/issues/75) - the e2e test clip now has a 1s keyframe interval.
- [#170](https://github.com/OverlayFox/VRC-Haven/issues/170) - the e2e tests and CodeQL now only run on a PR when it is marked as ready for review.
- [#170](https://github.com/OverlayFox/VRC-Haven/issues/170) - a new push to a PR now cancels its outdated CI runs.
- [#170](https://github.com/OverlayFox/VRC-Haven/issues/170) - merged the changelog and AI attribution checks into one CI job.

### Fixed

- [#94](https://github.com/OverlayFox/VRC-Haven/issues/94) - `EXT-X-MEDIA-SEQUENCE` and `EXT-X-DISCONTINUITY-SEQUENCE` no longer go backwards when a longer segment raises the target duration.
- [#102](https://github.com/OverlayFox/VRC-Haven/issues/102) - flagship and escort startup now fails when the HLS port is already in use instead of continuing without HLS.
- [#107](https://github.com/OverlayFox/VRC-Haven/issues/107) - "HLS playlist stopped advancing" is no longer logged every second after a publisher reconnects.
- [#111](https://github.com/OverlayFox/VRC-Haven/issues/111) - the dashboard now listens on `127.0.0.1` by default, as `.env.example` says. Set `DASHBOARD_ADDRESS=0.0.0.0` to reach it from other machines.
- [#136](https://github.com/OverlayFox/VRC-Haven/issues/136) - limited the demuxer's input buffer to 2 MiB, SRT packets are now dropped and logged when the host can't keep up.
- [#157](https://github.com/OverlayFox/VRC-Haven/issues/157) - an HLS segment that no keyframe ends within 5 seconds is now dropped and logged instead of growing in RAM.

## [v0.2.0] - 2026-12-30

### Added

- `bug_report.yml` and `feature_request.yml` to `ISSUE_TEMPLATE`
- added `.env.escort` to `.gitignore`
- added support marker for VideoTXL, USharpVideo and VizVid
- escorts can now send a stats packet to the flagship via SRT every second.
- added `HLS_MAX_UPLOAD_MBPS`, an escort's upload limit for its viewers.
- added checks to the Media Foundation test player that the stream is live and never gets a finite duration, which VRChat players such as VideoTXL and USharpVideo rely on to not seek in it.
- [#148](https://github.com/OverlayFox/VRC-Haven/issues/148) - added `HLS_REDIRECTION_TESTING`, a development mode where the flagship redirects every player to an escort and fails the stream while none is connected. It also accepts escorts without a known location.

### Changed

- the HLS link no longer carries the passphrase and stream ID, the playlist is always served at `/vrchaven.m3u8`.
- a rejected HLS request path now logs whether it was not at the root or not a playlist or segment.
- moved the README's e2e badge into the AV-Pro row and marked AV-Pro as not yet tested.
- [#109](https://github.com/OverlayFox/VRC-Haven/issues/109) - removed unused code and merged duplicate code and constants.
- the README roadmap now links to the tickets.
- [#138](https://github.com/OverlayFox/VRC-Haven/issues/138) - moved the Ansible guide to `docs/ansible.md` and shortened the README's Linode section to a link.
- [#138](https://github.com/OverlayFox/VRC-Haven/issues/138) - moved `test/mfplayer` and `testdata/e2e/clip.ts` into one `tests` folder.
- shortened ReadMe and added `getting-started.md`, `development.md`, `ansible.md` and moved `ai_disclosure.md` into `/docs`
- [#144](https://github.com/OverlayFox/VRC-Haven/issues/144) - references to the AI disclosure now point to `docs/ai_disclosure.md`.
- added `CONTRIBUTING.md` with the rules for using AI and shortened the README's AI disclosure.

### Fixed

- the flagship no longer redirects HLS segment requests to an escort, which can't serve the flagship's segments and answered 404.
- the escort redirect manifest is no longer cacheable, since the media playlist shares its URL.
- [#89](https://github.com/OverlayFox/VRC-Haven/issues/89) - the flagship no longer locks up when the publisher disconnects.
- [#92](https://github.com/OverlayFox/VRC-Haven/issues/92) - damaged AAC audio is now dropped instead of crashing the process or pinning a CPU core.
- [#118](https://github.com/OverlayFox/VRC-Haven/issues/118) - audio after an AAC frame with an invalid sample rate is no longer sent with timestamps that are one frame early.
- [#122](https://github.com/OverlayFox/VRC-Haven/issues/122) - a damaged AAC header with a wrong but valid sample rate no longer makes the audio timestamps jump.
- [#99](https://github.com/OverlayFox/VRC-Haven/issues/99) - the process no longer crashes when a publisher disconnects right after connecting.
- [#85](https://github.com/OverlayFox/VRC-Haven/issues/85) - the first HLS segments no longer miss their audio when a stream starts.
- [#108](https://github.com/OverlayFox/VRC-Haven/issues/108) - the flagship and escort now close their servers before they exit, and also shut down cleanly on SIGTERM.
- [#113](https://github.com/OverlayFox/VRC-Haven/issues/113) - an escort no longer connects to the flagship again while it shuts down.
- [#123](https://github.com/OverlayFox/VRC-Haven/issues/123) - the process no longer crashes when a publisher connects while the haven is closing.
- [#91](https://github.com/OverlayFox/VRC-Haven/issues/91) - damaged data and tracks with an unsupported codec are now skipped instead of stopping the stream.
- [#91](https://github.com/OverlayFox/VRC-Haven/issues/91) - a publisher whose stream has no usable H.264 video or no usable AAC audio for 5 seconds is now disconnected, so it can reconnect. The first 5 seconds start when it connects.
- [#91](https://github.com/OverlayFox/VRC-Haven/issues/91) - an escort now also reconnects to the flagship after closing the connection itself, and logs when that fails.
- [#91](https://github.com/OverlayFox/VRC-Haven/issues/91) - a lost packet can no longer produce a video frame with a timestamp that is hours off.
- [#142](https://github.com/OverlayFox/VRC-Haven/issues/142) - a viewer already watching on the flagship is no longer redirected when a closer escort connects.
- [#90](https://github.com/OverlayFox/VRC-Haven/issues/90) - viewer requests no longer fail when the flagship's location is unknown, the flagship now serves them itself.
- [#90](https://github.com/OverlayFox/VRC-Haven/issues/90) - the flagship now rejects escorts whose location is unknown, viewers were redirected to them wherever they really were.
- [#90](https://github.com/OverlayFox/VRC-Haven/issues/90) - the flagship now finds its location when `HAVEN_PUBLIC_ADDRESS` is a hostname.
- [#125](https://github.com/OverlayFox/VRC-Haven/issues/125) - closing an SRT connection right after it opened no longer causes a data race.
- [#80](https://github.com/OverlayFox/VRC-Haven/issues/80) - the Claude Code commit guard no longer blocks commands that don't commit, or marks their Go changes as reviewed.

## [alpha-0.1.0] - 2026-12-26

### Added

- implemented minimum SRT latency for calling clients
- added `CodeQL Advanced` to create security reports automatically.
- added Dependabot version updates for Go modules, GitHub Actions and Docker images.
- added CodeQL, Go version and license badges to the README.
- added AI_DISCLOSURE to README and as a file
- added `make ansible-setup`, `make ansible-deploy` and `make ansible-destroy`.
- added end-to-end tests (`make e2e`, build tag `e2e`) that publish a pre-encoded test clip over SRT and check the HLS output against what Windows Media Foundation, the backend of VRChat's AV-Pro player on PC, needs.
- added a Windows CI job that plays the HLS stream through Windows Media Foundation with a small .NET test player in `test/mfplayer`.
- added a Claude Code setup (`CLAUDE.md`, `.claude/`) with Go and video streaming reviewer agents, run by a hook before Claude commits Go changes, a `bug-ticket` agent and a `/haven-review` command.
- added a CI check that rejects AI attribution in PR commits and descriptions, and a PR template that links the fixed issue.

### Changed

- changed the README's SupportedPlayer section to be a table instead of a list.
- the Ansible deployment reads all settings from one `scripts/ansible/haven.yml` instead of `credentials/<linode username>.yml` and `-e` flags.
- the Ansible deployment has no default regions anymore and fails if an escort doesn't serve HLS after starting.
- changed config system to now use `koanf` and be able to set defaults, distinguish between flagship, escort and shared required variables and validate variables more easily.
- updated `actions/checkout` and `actions/setup-go` to versions that run on Node.js 24.
- the changelog check no longer runs on Dependabot PRs.
- the README build badge now points to the `OverlayFox/VRC-Haven` repository.
- updated the README
- `docker-compose.yml` now runs a flagship with `docker compose up -d` or an escort with `docker compose up -d escort`, with all settings written directly in the file instead of a `.env`, and the README setup is now Docker-first.
- moved the resource limits and pprof settings for `make performance-test` into `docker-compose.perf.yml`.

### Removed

- removed untruthful line from ReadMe
- removed unnecessary rtsp package which was left over from alpha testing

## [alpha-0.0.1] - 2026-10-22

### Added

- dynamic calculations for SRT latency
- added a pprof server on `PPROF_ADDR` (off when empty) for `go tool pprof`
- added HLS server and connection play out for last-mile stream instead of RTSP
- added SRT-Pull for escorts
- added HLS debug logging for viewers, segments and stalls
- added a dashboard on port 80 (`DASHBOARD_PORT`) with a JSON API at `/api/status`: the flagship shows its publisher, escorts with location and SRT stats, readers redirected per escort and HLS clients with their status, escorts show their upstream link and HLS clients
- added optional basic auth for the dashboard via `DASHBOARD_USER` and `DASHBOARD_PASSWORD`
- the passphrase and stream ID are set with `HAVEN_PASSPHRASE` and `HAVEN_STREAM_ID` instead of being hardcoded
- escorts read the flagship's SRT address from `FLAGSHIP_SRT_ADDR` and their HLS port from `HLS_PORT`
- added Ansible playbooks in `scripts/ansible` that deploy escorts to Linode
- escorts advertise the address they serve HLS on (`HLS_PUBLIC_ADDR`, defaults to their IP and HLS port)
- the HLS playlist survives a publisher reconnect: players keep polling the held playlist while the publisher is gone, and a publisher back within 30 seconds continues it after an `#EXT-X-DISCONTINUITY` with the same segment names and an increasing media sequence
- a publisher that does not reconnect within 30 seconds ends the HLS playlist with `#EXT-X-ENDLIST`, so players report the stream as ended instead of freezing, the ended playlist is discarded 10 seconds later
- the dashboard shows when the HLS stream is waiting for its publisher or has ended (`ended` in `/api/status`)

### Changed

- improved Database cleanup
- HLS escort redirect only keeps path and query of the request
- cleaned up logging: no more per-request, per-segment and per-frame lines, every HLS player line carries `client_ip` and `viewer_id`, consistent `node`/`component`/`module` fields, full timestamps, no colors when not writing to a terminal, `LOG_LEVEL` and `LOG_FORMAT` environment variables
- HLS redirect logs no longer include the stream passphrase
- the escort SRT stream ID is now `escort:<stream id>:<hls address>`, escorts without an HLS address are rejected
- an HLS connection now closes itself when its buffer subscription ends, so the next request starts a fresh one instead of serving a frozen playlist
- packets are no longer cloned per escort, gosrt copies the payload itself
- HLS requests while no publisher is live and no playlist is held now get a 503 with `Retry-After: 5` instead of a 500, and no longer log an error per request

### Removed

- removed RTSP server and connection due to VR-Chat not implementing RTSP return codes

### Fixed

- public ip address is now resolved from the haven when it starts
- started reading from escort to remove them from Haven once they return `io.EOF`
- fixed VR-Chat freezing on the first frame of HLS streams
- fixed VR-Chat freezing when the publisher disconnects, players got 500s for the playlist and then a new playlist whose media sequence went back to 0
- fixed SRT packets being dropped before the demuxer
- fixed HLS audio not being marked as random access
- fixed viewers being redirected to the escort's SRT source port instead of its HLS server
- fixed a data race on the escort list and a crash when looking up the closest escort without a publisher
- fixed escorts reconnecting with a different stream ID than they first connected with
- fixed every new HLS muxer starting its cleanup goroutine twice
- fixed SRT packets being dropped when gosrt delivers a burst faster than the haven reads it, the SRT reader now waits instead of dropping
- fixed the flagship disconnecting an escort when its SRT write queue is momentarily full
- fixed a crash when a publisher disconnects while frames are still being written into its buffer, the publisher's pipeline now stops before the buffer is closed
- fixed data races on the haven's publisher, demuxer and buffer fields
- fixed a data race and a crash in HLS metadata extraction when the stream ends before SPS/PPS and the audio config arrive
- fixed HLS connections hanging on close while their frame channels were full
- fixed a data race on the buffer's write position and crashes when a viewer subscribes while the buffer closes
- fixed the keyframe index growing for as long as a publisher stays connected
- fixed viewers that failed to subscribe staying in the haven and leaking their context and partial subscription
- fixed rejected SRT handshakes leaking a context
- fixed escort connections to the flagship never closing their SRT socket
- fixed the demuxer goroutine waiting forever after its input stops
- fixed the SRT server hanging on shutdown when connection requests were still queued
- fixed escorts retrying a failed connection to the flagship every 100ms forever, the delay now doubles up to 10 seconds
