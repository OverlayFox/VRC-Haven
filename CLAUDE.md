# VRC-Haven

Self-hosted streaming network for VRChat, written in Go. A flagship takes one SRT stream from OBS, demuxes the MPEG-TS and serves it as HLS. Escorts pull the stream from the flagship over SRT and serve the viewers close to them. It has to run in a tiny RAM and CPU footprint on both Windows and Linux.

## The rules

The AI Disclosure in [CONTRIBUTING.md](CONTRIBUTING.md#ai-disclosure) is the source of truth. AI is a tool here, not a decision maker: "A computer can never be held accountable, therefore a computer must never make a management decision." (IBM, 1979)

- **You suggest, the human decides.** Ask before making any change the user did not ask for.
- **Stay inside "How AI Is Used"** in CONTRIBUTING.md: improve, refactor, debug, test and document the code that exists. Do not add dependencies, swap libraries, change the architecture or rewrite large parts of the code. If you think one of those is needed, explain why and let the human decide.
- **Keep it simple, stupid.** Make the smallest, simplest change that solves the problem. No speculative abstractions, options or layers.
- **Memory and CPU come first.** Avoid allocations and copies per frame or packet in hot paths, reuse buffers, and don't add goroutines or buffers per viewer without a reason. Code must behave the same on Windows and Linux.
- **Comments only for the unusual.** Comment a variable or function only when it does something out of the ordinary. Obvious code gets no comment and no doc comment.
- **Tests are fair game.** Unit and e2e tests may be written fully by AI to lock in behaviour.
- **No AI attribution anywhere.** No `Co-Authored-By` trailers for an AI, and no "Generated with" lines in commits, PRs or issues. The human who pushes the code owns it.
- Every PR updates [CHANGELOG.md](CHANGELOG.md) under `[Unreleased]`, because CI checks for it.
  - Keep each line short, simple and direct about what it fixed or changed.
  - If a ticket exists, start the line with a link to it: `[#86](https://github.com/OverlayFox/VRC-Haven/issues/86) - description goes here`.

## Bugs

Every bug gets a GitHub issue, and the PR that fixes it links to it with `Fixes #<number>`.
When you find a bug, tell the user and ask whether it needs a ticket. Only if they say yes, use the `bug-ticket` agent to open it.

## Reviews

- The `go-reviewer` and `streaming-reviewer` agents review changes. A hook runs them before Claude commits Go changes.
- `/haven-review [PR number | branch]` reviews someone else's work.
- Reviewers report and never fix. Show their findings to the user and change only what the user picks.

## Commands

```sh
make build     # go build ./...
make test      # go test -race ./...
make e2e       # end-to-end HLS tests (build tag e2e)
make lint      # golangci-lint
make lint-fix
```
