#!/usr/bin/env bash
# Start an upstream sync on a new branch.
#
#   .github/cria/sync-upstream.sh v2.9.0   # an upstream release tag (the normal case)
#   .github/cria/sync-upstream.sh main     # upstream main, when a fix can't wait
#
# Then resolve any conflicts, regenerate generated files, push the branch and
# open a PR titled "chore: merge upstream <ref> (merge commit)" with the
# upstream-sync label. Merge it with "Create a merge commit", never squash.
set -euo pipefail

ref=${1:?usage: sync-upstream.sh <upstream tag, e.g. v2.9.0 | main>}

# Files Cria replaces keep our version (see .gitattributes).
git config merge.ours.driver true

git remote get-url upstream >/dev/null 2>&1 ||
	git remote add upstream https://github.com/go-vikunja/vikunja.git
git fetch --quiet upstream main --tags

git switch --quiet main
git pull --quiet --ff-only

if [ "$ref" = main ]; then
	target=upstream/main
	branch="sync/upstream-main-$(date +%Y%m%d)"
else
	target="refs/tags/$ref"
	branch="sync/upstream-$ref"
fi
git switch --quiet -c "$branch"

if git merge --no-ff --no-edit -m "chore: merge upstream $ref" "$target"; then
	echo "Merged $ref cleanly on $branch."
else
	echo "Conflicts to resolve on $branch (then: git commit --no-edit):"
	git diff --name-only --diff-filter=U
fi
echo "Next: regenerate generated files (API spec, frontend client), run the checks, push, open the PR."
