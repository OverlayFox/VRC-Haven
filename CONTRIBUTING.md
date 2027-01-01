# Contributing to VRC-Haven

Thanks for helping out! This page covers how to report bugs, how to submit changes and how AI may be used in this project.

## Reporting bugs

Every bug gets a [GitHub issue](https://github.com/OverlayFox/VRC-Haven/issues). Check first whether one already exists, then describe what you did, what you expected and what happened instead. Logs with `LOG_LEVEL=debug` help a lot, but remove IP addresses, passphrases and stream IDs before you post them.

## Setting up

You need the Go version from [`go.mod`](go.mod) and `make`. `make install-dev` installs the linter.

| Command         | What it does                          |
| --------------- | ------------------------------------- |
| `make build`    | Builds everything                     |
| `make test`     | Runs the tests with the race detector |
| `make coverage` | Shows the test coverage in percent    |
| `make e2e`      | Runs the end-to-end HLS tests         |
| `make lint`     | Runs the linter                       |
| `make lint-fix` | Runs the linter and fixes what it can |

The [development guide](docs/development.md) covers logging, live state and profiling.

## Making changes

- **Keep it simple, stupid.** Make the smallest, simplest change that solves the problem.
- **Memory and CPU come first.** VRC-Haven has to run on tiny servers, so avoid allocations and copies per frame or packet.
- **Windows and Linux.** Code must behave the same on both.
- **Comments only for the unusual.** Obvious code needs no comment.
- **Talk first about big changes.** Open an issue before you add a dependency, change the architecture or rewrite large parts of the code.

## Opening a pull request

- Open it as a draft. Click "Ready for review" when you are done, which starts the e2e tests and CodeQL. The e2e tests have to pass before the PR can be merged.
- If you push again after that, convert the PR back to a draft and click "Ready for review" once more, because the e2e tests have to pass on the latest commit.
- Update [`CHANGELOG.md`](CHANGELOG.md) under `[Unreleased]` with a short line about what changed. Start it with a link to the issue if there is one.
- Link the issue that a bug fix closes (`Fixes #123`).
- Make sure `make test` and `make lint` pass.
- Leave out AI signatures. CI rejects AI `Co-Authored-By` trailers and "Generated with" lines.

By contributing, you agree that your work is released under the [MIT License](LICENSE).

## Using AI

> "A computer can never be held accountable, therefore a computer must never make a management decision." (IBM, 1979)

**TLDR:** <br>
AI is a tool, not a medium or decision maker. <br>
It is allowed to support you but it's not there to do the work for you. <br>
You are responsible for your own code and you will be blocked if you submit AI generated pull requests and can't answer questions about it.

You may use AI to:

- **Improve and refactor** existing code.
- **Debug** and look into possible solutions.
- **Write tests.** AI may write unit and e2e tests in full, because they lock in behaviour that a human has already decided on.
- **Write and improve documentation.**

AI does not choose the tech stack, add dependencies or rewrite large parts of the code. People make those decisions.

Contributors must:

- Review and understand any AI-generated code they submit.
- Verify that submitted code behaves as intended.
- Ensure that contributions comply with the project's licensing and contribution requirements.
- Remain accountable for the correctness, quality, and originality of their contributions. "The AI wrote it" is not an excuse.
- Keep AI signatures out of commits and pull requests. Commits carry only the name of the person who made them. This is done to make it easier to find the responsible person for the committed code and make it harder to blame AI for it.

Maintainers may request clarification about AI involvement where necessary.

The [AI disclosure](docs/ai_disclosure.md) describes how the project itself uses AI.
