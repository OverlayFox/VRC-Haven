---
description: Run the Go and video streaming reviewers on a PR, a branch, or the uncommitted changes
argument-hint: "[PR number | branch]"
---

Review target: `$ARGUMENTS`

1. Work out the scope without touching the working tree:
   - empty: uncommitted changes, `git diff HEAD`
   - a number: run `git fetch origin pull/<n>/head:refs/review/pr-<n>`, then use `git diff main...refs/review/pr-<n>` and read files with `git show refs/review/pr-<n>:<path>`
   - anything else, treated as a branch: `git diff main...<branch>`
2. Run the `go-reviewer` and `streaming-reviewer` agents in parallel. Give each one the exact commands for the scope from step 1.
3. Merge their findings into one list, most severe first. Drop duplicates and keep `file:line` for each finding.
4. Show the list to the user and ask which findings, if any, to act on. Don't change any code yourself, and don't post anything to GitHub unless the user asks.
5. For each finding the user calls a bug, ask whether it needs a ticket. If the user says yes, use the `bug-ticket` agent.
