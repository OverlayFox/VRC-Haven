#!/bin/sh
# Run with: sh .claude/hooks/guard-commit_test.sh
# Every case runs in a throwaway repo with an uncommitted Go change.

guard="$(cd "$(dirname "$0")" && pwd)/guard-commit.sh"
repo=$(mktemp -d)
trap 'rm -rf "$repo"' EXIT
cd "$repo" || exit 1
git init -q
echo 'package a' >a.go
git add a.go
git -c user.name=test -c user.email=test@example.com -c commit.gpgsign=false commit -qm init
echo 'var x = 1' >>a.go

failed=0

# check <name> <commit|pr> <exit code> <stamp: yes|no> <command as a JSON string body>
check() {
	rm -f .git/claude-reviewed
	printf '{"tool_name":"Bash","tool_input":{"command":"%s","description":"git commit and gh pr create"},"tool_use_id":"x"}' "$5" |
		sh "$guard" "$2" 2>/dev/null
	code=$?
	stamp=no
	[ -f .git/claude-reviewed ] && stamp=yes
	if [ "$code" = "$3" ] && [ "$stamp" = "$4" ]; then
		echo "ok   $1"
	else
		echo "FAIL $1: exit $code (want $3), stamp $stamp (want $4)"
		failed=1
	fi
}

check 'plain commit' commit 2 yes 'git commit -m \"msg\"'
check 'chained commit' commit 2 yes 'git add a.go && git commit -m \"msg\"'
check 'commit on a later line' commit 2 yes 'make test\ngit commit -m \"msg\"'
check 'commit with a heredoc message' commit 2 yes 'git commit -m \"$(cat <<'"'EOF'"'\nit'"'"'s a \"message\"\nEOF\n)\"'
check 'commit after a heredoc' commit 2 yes 'cat > f <<EOF\nit'"'"'s text\nEOF\ngit commit -m x'
check 'commit after an apostrophe in a comment' commit 2 yes '# don'"'"'t stop\ngit commit -m '"'x'"
check 'commit after a << that is no heredoc' commit 2 yes 'echo \"a <<b\"\ngit commit -m x'

check 'other command' commit 0 no 'make build && make test'
check 'other git command' commit 0 no 'git commit-graph write'
check 'heredocs without a commit' commit 0 no 'python3 - <<'"'EOF'"'\nprint(1)\nEOF\ncat > f <<'"'EOF'"'\nx\nEOF\nmake build && make test'
check 'commit mentioned in a heredoc' commit 0 no 'cat > f.md <<'"'EOF'"'\nrun git commit now\nEOF\ngh issue create --body-file f.md'
check 'commit mentioned in an indented heredoc' commit 0 no 'cat > f.md <<-EOF\n\tgit commit\n\tEOF\nls'
check 'commit mentioned in quotes' commit 0 no 'echo \"it'"'"'s git commit\" '"'or git commit'"
check 'commit mentioned in a comment' commit 0 no 'ls # then git commit'

check 'AI attribution in a commit' commit 2 no 'git commit -m \"x\n\nCo-Authored-By: Claude <a@b.c>\"'
check 'AI attribution in a PR' pr 2 no 'gh pr create --body \"Generated with Claude\"'
check 'AI attribution in another command' commit 0 no 'grep -r \"Co-Authored-By: Claude\" .'
check 'PR without AI attribution' pr 0 no 'gh pr create --fill'

rm -f .git/claude-reviewed
for want in 2 0; do
	printf '{"tool_input":{"command":"git commit -m x"}}' | sh "$guard" commit 2>/dev/null
	code=$?
	if [ "$code" = "$want" ]; then
		echo "ok   same commit exits $want"
	else
		echo "FAIL same commit: exit $code (want $want)"
		failed=1
	fi
done

exit $failed
