#!/bin/sh
# Claude Code PreToolUse hook for `git commit` (arg: commit) and `gh pr create` (arg: pr).
# Exit 2 blocks the call and hands stderr back to Claude.

input=$(cat)

# Same pattern as the check-ai-signature job in .github/workflows/go.yml.
pattern='co-authored-by:.{0,60}(claude|anthropic|copilot|openai|chatgpt|gemini|cursor)|generated (with|by) .{0,30}(claude|copilot|chatgpt|gemini|cursor)'
if printf '%s' "$input" | grep -qiE "$pattern"; then
	echo "Remove the AI attribution. Commits and PRs here carry only the human author, who owns the change (see docs/ai_disclosure.md)." >&2
	exit 2
fi

[ "$1" = commit ] || exit 0

# Review each distinct set of uncommitted Go changes once: the stamp holds the hash of the last reviewed diff.
diff=$(git diff HEAD -- '*.go' 2>/dev/null)
[ -n "$diff" ] || exit 0
hash=$(printf '%s' "$diff" | git hash-object --stdin)
stamp="$(git rev-parse --git-dir)/claude-reviewed"
[ "$(cat "$stamp" 2>/dev/null)" = "$hash" ] && exit 0
printf '%s\n' "$hash" >"$stamp"

cat >&2 <<'EOF'
These Go changes have not been reviewed yet. Before committing:
1. Run the go-reviewer and streaming-reviewer agents in parallel on the uncommitted changes (git diff HEAD).
2. Show the user their findings. Do not fix anything the user has not picked.
3. Commit only once the user says to. Running the same commit again passes this check.
EOF
exit 2
