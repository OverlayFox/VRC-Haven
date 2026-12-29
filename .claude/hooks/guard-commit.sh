#!/bin/sh
# Claude Code PreToolUse hook for `git commit` (arg: commit) and `gh pr create` (arg: pr).
# Exit 2 blocks the call and hands stderr back to Claude.

input=$(cat)

# The "if" filter in settings.json also lets through commands it can't parse, so check the command itself.
# awk instead of jq, because jq is not installed everywhere.
printf '%s\n' "$input" | awk -v mode="$1" '
match($0, /"command" *: *"([^"\\]|\\.)*"/) {
	cmd = substr($0, RSTART, RLENGTH)
	sub(/^"command" *: *"/, "", cmd)
	sub(/"$/, "", cmd)
	gsub(/\\\\/, "\001", cmd)
	gsub(/\\n/, "\n", cmd)
	gsub(/\\t/, "\t", cmd)
	gsub(/\\"/, "\"", cmd)
	gsub(/\001/, "\\\\", cmd)

	# Drop heredoc bodies. Without a closing word it was no heredoc, so the held lines are kept.
	n = split(cmd, lines, "\n")
	cmd = held = word = ""
	for (i = 1; i <= n; i++) {
		if (word != "") {
			line = lines[i]
			sub(/^\t+/, "", line)
			held = held "\n" lines[i]
			if (line == word) held = word = ""
			continue
		}
		cmd = cmd "\n" lines[i]
		if (match(lines[i], /<<-?[ \t]*["\047\\]?[A-Za-z_][A-Za-z0-9_]*/)) {
			word = substr(lines[i], RSTART, RLENGTH)
			sub(/^<<-?[ \t]*["\047\\]?/, "", word)
		}
	}
	cmd = cmd held

	# Drop quoted text and comments (\047 is a single quote).
	gsub(/"([^"\\]|\\.)*"|\047[^\047]*\047|\\.|(^|[ \t\n])#[^\n]*/, "", cmd)

	want = mode == "commit" ? "git[ \t]+commit" : "gh[ \t]+pr[ \t]+create"
	if (cmd ~ ("(^|[^A-Za-z0-9_.-])" want "([^A-Za-z0-9_-]|$)")) found = 1
}
END { exit !found }' || exit 0

# Same pattern as the check-ai-signature job in .github/workflows/go.yml.
pattern='co-authored-by:.{0,60}(claude|anthropic|copilot|openai|chatgpt|gemini|cursor)|generated (with|by) .{0,30}(claude|copilot|chatgpt|gemini|cursor)'
if printf '%s' "$input" | grep -qiE "$pattern"; then
	echo "Remove the AI attribution. Commits and PRs here carry only the human author, who owns the change (see CONTRIBUTING.md)." >&2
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
