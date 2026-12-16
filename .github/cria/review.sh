#!/usr/bin/env bash
# Agentic PR reviews. Used by .github/workflows/cria-review.yml.
#
#   review.sh context   write the PR, linked issues, comments and diff to $DIR/context
#   review.sh run       run the reviewer for $KIND, write $DIR/report.md
#   review.sh post      post or update the $KIND comment on the PR
#
# Env: DIR (holds branch/ and context/), KIND (security|standards), REPO, PR,
# BASE, HEAD, plus GH_TOKEN for context and post, CLAUDE_CODE_OAUTH_TOKEN for run.
# The reviewer never gets GH_TOKEN, and context and post never get the OAuth token.
# CI runs this script and the prompts from the default branch, never from the PR.
set -euo pipefail

HERE=$(cd "$(dirname "$0")" && pwd)
MODEL=claude-opus-5-5
EFFORT=high
MARKER="<!-- cria-review:${KIND:-none} -->"
ANY_MARKER="<!-- cria-review:"

title() {
	case "$KIND" in
	security) echo "Security Review" ;;
	standards) echo "Code Standards Review" ;;
	*) echo "unknown review kind: $KIND" >&2; exit 1 ;;
	esac
}

context() {
	local c="$DIR/context"
	mkdir -p "$c"

	gh pr view "$PR" -R "$REPO" --json title,author,baseRefName,headRefName,body \
		--jq '"# PR #'"$PR"': \(.title)\n\nAuthor: \(.author.login)\nBase: \(.baseRefName)\nBranch: \(.headRefName)\n\n\(.body)"' \
		>"$c/pr.md"

	# Issues the PR closes, with their comments.
	: >"$c/issues.md"
	local n
	for n in $(gh pr view "$PR" -R "$REPO" --json closingIssuesReferences --jq '.closingIssuesReferences[].number'); do
		gh issue view "$n" -R "$REPO" --json title,author,body,comments \
			--jq '"# Issue #'"$n"': \(.title)\n\nAuthor: \(.author.login)\n\n\(.body)\n\n" + ([.comments[] | "## Comment by \(.author.login)\n\n\(.body)\n"] | join("\n"))' \
			>>"$c/issues.md"
	done
	[ -s "$c/issues.md" ] || echo "The PR names no issue it closes." >"$c/issues.md"

	# Every comment and review, leaving out these reviews' own earlier reports.
	{
		gh api --paginate "repos/$REPO/issues/$PR/comments" \
			--jq '.[] | select(.body | contains("'"$ANY_MARKER"'") | not) | "## Comment by \(.user.login)\n\n\(.body)\n"'
		gh api --paginate "repos/$REPO/pulls/$PR/reviews" \
			--jq '.[] | select(.body != "") | "## Review (\(.state)) by \(.user.login)\n\n\(.body)\n"'
		gh api --paginate "repos/$REPO/pulls/$PR/comments" \
			--jq '.[] | "## Review comment by \(.user.login) on \(.path):\(.line // .original_line)\n\n\(.body)\n"'
	} >"$c/comments.md"
	[ -s "$c/comments.md" ] || echo "No comments." >"$c/comments.md"

	git -C "$DIR/branch" diff --no-color "$BASE...$HEAD" >"$c/diff.patch"
	git -C "$DIR/branch" diff --no-color --stat=200 "$BASE...$HEAD" >"$c/files.txt"
}

run() {
	title >/dev/null
	[ -n "${CLAUDE_CODE_OAUTH_TOKEN:-}" ] || { echo "CLAUDE_CODE_OAUTH_TOKEN is not set" >&2; exit 1; }
	cd "$DIR"
	# Only Read, Grep and Glob, only inside $DIR: dontAsk denies everything else.
	# No settings, hooks, CLAUDE.md or MCP servers from the branch are loaded.
	claude -p "$(cat "$HERE/review/$KIND.md")" \
		--append-system-prompt "$(cat "$HERE/review/system.md")" \
		--model "$MODEL" --effort "$EFFORT" \
		--tools "Read,Grep,Glob" --permission-mode dontAsk \
		--setting-sources "" --settings '{"disableAllHooks":true}' --strict-mcp-config \
		--no-session-persistence --max-turns 80 \
		--output-format json >"$DIR/result.json" || true

	if [ "$(jq -r '.is_error' "$DIR/result.json" 2>/dev/null)" != "false" ]; then
		jq -r '.result // .subtype' "$DIR/result.json" >&2 2>/dev/null || cat "$DIR/result.json" >&2
		exit 1
	fi
	jq -r '.result' "$DIR/result.json" >"$DIR/report.md"
	rm "$DIR/result.json"

	# The token never belongs in a report.
	if grep -qF -- "$CLAUDE_CODE_OAUTH_TOKEN" "$DIR/report.md"; then
		echo "report contains the OAuth token; not posting" >&2
		rm "$DIR/report.md"
		exit 1
	fi
	[ -s "$DIR/report.md" ] || { echo "empty report" >&2; exit 1; }
}

post() {
	local body="$DIR/comment.md" id
	{
		echo "# $(title)"
		echo "$MARKER"
		echo
		# Break @mentions so a report can't notify anyone.
		sed 's/@\([A-Za-z0-9]\)/@\xe2\x80\x8b\1/g' "$DIR/report.md"
		echo
		echo "<sub>Reviewed ${HEAD:0:9} with $MODEL ($EFFORT effort). Advisory: it cannot approve or block.</sub>"
	} >"$body"

	id=$(gh api --paginate "repos/$REPO/issues/$PR/comments" \
		--jq '.[] | select(.user.login == "github-actions[bot]" and (.body | contains("'"$MARKER"'"))) | .id' | head -1)
	if [ -n "$id" ]; then
		jq -n --rawfile b "$body" '{body: $b}' | gh api -X PATCH "repos/$REPO/issues/comments/$id" --input - >/dev/null
	else
		jq -n --rawfile b "$body" '{body: $b}' | gh api -X POST "repos/$REPO/issues/$PR/comments" --input - >/dev/null
	fi
}

case "${1:-}" in
context | run | post) "$1" ;;
*) echo "usage: $0 context|run|post" >&2; exit 2 ;;
esac
