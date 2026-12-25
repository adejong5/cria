#!/usr/bin/env bash
# Cria policy checks, run by .github/workflows/cria-ci.yml.
#
#   ci.sh site-data       fail if site-specific terms appear in Cria's changes
#   ci.sh secrets         gitleaks over Cria's own commits
#   ci.sh upstream-sync   upstream may only arrive through a proper sync PR
#   ci.sh release-tag     a pushed tag must be cria-vX.Y.Z or cria-vX.Y.Z-beta.N,
#                         on a commit on main
#   ci.sh apk-version-code   print the Android app's version code for the
#                         release tag in TAG
#   ci.sh release-rank    is the tag the highest release / highest of its X.Y?
#   ci.sh image-version   print the version built into the image (TAG: the tag
#                         it is built from, if any)
#   ci.sh upstream-version <commit> [--abbrev=0]   upstream's describe of a commit
#   ci.sh fetch-upstream-tags   fetch upstream's v* tags (run before the two above)
#   ci.sh cria-version <commit> [--abbrev=0]       Cria's describe, release tags only
#
# Env: EVENT (pull_request|push), BASE and HEAD (commit SHAs), and for PRs
# PR_TITLE, PR_BODY, PR_LABELS (comma-separated). site-data also needs
# CRIA_SITE_DENYLIST (see docs/cria/contributing.md).
#
# In an upstream sync, only Cria's side is checked: upstream's own commits are
# not ours to police.
set -euo pipefail

UPSTREAM_URL=https://github.com/go-vikunja/vikunja
RELEASE_TAG_RE='^cria-v[0-9]+\.[0-9]+\.[0-9]+$'
# A beta of a release to come: published, and never latest or its X.Y.
BETA_TAG_RE='^cria-v[0-9]+\.[0-9]+\.[0-9]+-beta\.[0-9]+$'

fetch_upstream() {
	git show-ref --quiet refs/upstream/heads/main && return 0
	git fetch --quiet --no-tags "$UPSTREAM_URL" \
		'+refs/heads/main:refs/upstream/heads/main' \
		'+refs/tags/v*:refs/upstream/tags/v*'
}

# The newest upstream commit merged in BASE..HEAD, or nothing.
upstream_merge() {
	local m p2
	for m in $(git rev-list --merges "$BASE..$HEAD"); do
		p2=$(git rev-parse "$m^2")
		if [ -n "$(git for-each-ref --count=1 --contains "$p2" refs/upstream)" ] &&
			! git merge-base --is-ancestor "$p2" "$BASE"; then
			echo "$p2"
			return 0
		fi
	done
}

# Line numbers (1-based) of lines in file $1 that contain a denylisted term.
# $SUB holds terms matched anywhere, $WORD terms matched as whole words only.
matching_lines() {
	{
		grep -n -F -i -f "$SUB" "$1" || true
		grep -n -F -i -w -f "$WORD" "$1" || true
	} | cut -d: -f1 | sort -un
}

# True if stdin contains a denylisted term.
contains_term() {
	local t
	t=$(mktemp)
	cat >"$t"
	[ -n "$(matching_lines "$t")" ]
}

site_data() {
	fetch_upstream
	local list added up hits=0 n c
	list=$(mktemp)
	added=$(mktemp)
	SUB=$(mktemp)
	WORD=$(mktemp)
	printf '%s\n' "${CRIA_SITE_DENYLIST:-}" | tr -d '\r' |
		sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//' |
		grep -v -e '^$' -e '^#' >"$list" || true
	if [ ! -s "$list" ]; then
		echo "::error::The CRIA_SITE_DENYLIST secret is missing or empty."
		exit 1
	fi
	# "word:term" matches whole words only; any other line matches anywhere.
	sed -n 's/^word:[[:space:]]*//p' "$list" | grep -v '^$' >"$WORD" || true
	grep -v '^word:' "$list" >"$SUB" || true
	# Mask every term so none can ever show up in the log.
	cat "$SUB" "$WORD" | while IFS= read -r n; do echo "::add-mask::$n"; done

	local diffspec logrange
	up=$(upstream_merge)
	if [ -n "$up" ]; then
		# Sync: check everything Cria has on top of the merged upstream commit.
		diffspec=("$up" "$HEAD")
		logrange=("$BASE..$HEAD" --not --glob='refs/upstream/*')
	else
		diffspec=("$BASE...$HEAD")
		logrange=("$BASE..$HEAD")
	fi

	# Added lines as "path:line<TAB>text". Only the location is ever printed.
	git diff --no-color --no-ext-diff --unified=0 "${diffspec[@]}" | awk '
		/^\+\+\+ / { f = substr($0, 7); next }
		/^@@/ { split($3, a, ","); n = substr(a[1], 2); next }
		/^\+/ { print f ":" n "\t" substr($0, 2); n++ }
	' >"$added"
	local texts
	texts=$(mktemp)
	cut -f2- "$added" >"$texts"
	for n in $(matching_lines "$texts"); do
		echo "::error::Site-specific term at $(sed -n "${n}p" "$added" | cut -f1)"
		hits=1
	done
	if git diff --name-only "${diffspec[@]}" | contains_term; then
		echo "::error::Site-specific term in a file path"
		hits=1
	fi
	for c in $(git rev-list "${logrange[@]}"); do
		# GitHub no-reply addresses only carry the account name, which the
		# repo URL already shows.
		if { git log -1 --format='%ae%n%ce' "$c" | grep -v -i '@users\.noreply\.github\.com$' || true; git log -1 --format=%B "$c"; } |
			contains_term; then
			echo "::error::Site-specific term in commit ${c:0:9} (message or email)"
			hits=1
		fi
	done
	if printf '%s\n' "${PR_TITLE:-}" | contains_term; then
		echo "::error::Site-specific term in the PR title"
		hits=1
	fi
	if printf '%s\n' "${PR_BODY:-}" | contains_term; then
		echo "::error::Site-specific term in the PR description"
		hits=1
	fi
	[ "$hits" = 0 ] && echo "No site-specific terms found."
	exit "$hits"
}

secrets() {
	fetch_upstream
	local opts="$BASE..$HEAD"
	[ -n "$(upstream_merge)" ] && opts="$BASE..$HEAD --not --glob=refs/upstream/*"
	gitleaks detect --source . --redact --no-banner --log-opts="$opts"
}

upstream_sync() {
	fetch_upstream
	if [ "$EVENT" = push ]; then
		# A sync must land as a merge commit. Squashed, it flattens upstream's
		# history and every later sync conflicts on everything.
		local subj parents
		subj=$(git log -1 --format=%s "$HEAD")
		parents=$(git log -1 --format=%p "$HEAD" | wc -w)
		if [[ "$subj" == "chore: merge upstream"* ]] && [ "$parents" -lt 2 ]; then
			echo "::error::An upstream sync landed without a merge commit. Revert it and merge the sync PR again with 'Create a merge commit'."
			exit 1
		fi
		echo "OK"
		return 0
	fi

	local up total own labeled=0 bad=0
	up=$(upstream_merge)
	total=$(git rev-list --count "$BASE..$HEAD")
	own=$(git rev-list --count "$BASE..$HEAD" --not --glob='refs/upstream/*')
	[[ ",${PR_LABELS:-}," == *",upstream-sync,"* ]] && labeled=1

	if [ -n "$up" ]; then
		local name
		name=$(git for-each-ref --points-at "$up" --format='%(refname:lstrip=3)' refs/upstream/tags | head -1)
		echo "Upstream sync, merging upstream ${name:-commit} ${up:0:9}."
		if [[ "${PR_TITLE:-}" != "chore: merge upstream "*"(merge commit)" ]]; then
			echo "::error::Sync PR title must be 'chore: merge upstream <tag or main> (merge commit)'."
			bad=1
		fi
		if [ "$labeled" = 0 ]; then
			echo "::error::Sync PRs need the upstream-sync label."
			bad=1
		fi
		exit "$bad"
	fi
	if [ "$total" != "$own" ]; then
		echo "::error::This PR brings in upstream commits without merging them. Upstream only arrives through a sync PR (.github/cria/sync-upstream.sh)."
		exit 1
	fi
	if [ "$labeled" = 1 ] || [[ "${PR_TITLE:-}" == "chore: merge upstream"* ]]; then
		echo "::error::Marked as an upstream sync, but it doesn't merge any upstream commits."
		exit 1
	fi
	echo "Not an upstream sync; no upstream commits included."
}

# Env: TAG (the tag name).
# The Android app's version code for the release tag in TAG: the number
# Android compares to decide whether an APK is an update. Each release has a
# higher one than every release and beta before it:
#   X.Y.Z-beta.N -> X*1000000 + Y*10000 + Z*100 + N   (N up to 98)
#   X.Y.Z        -> X*1000000 + Y*10000 + Z*100 + 99
apk_version_code() {
	local v=${TAG#cria-v} beta=99 is_beta=0
	if [[ "$TAG" =~ $BETA_TAG_RE ]]; then
		is_beta=1
		beta=${v##*-beta.}
		v=${v%-beta.*}
	elif ! [[ "$TAG" =~ $RELEASE_TAG_RE ]]; then
		echo "::error::Not a release tag: '$TAG'." >&2
		exit 1
	fi
	local major minor patch
	IFS=. read -r major minor patch <<<"$v"
	# Told by their length first: a number too long for the shell's
	# arithmetic would wrap around, and pass for a small one.
	if ((${#major} > 4 || ${#minor} > 4 || ${#patch} > 4 || ${#beta} > 4)); then
		echo "::error::'$TAG' has no version code: a number in it is too long." >&2
		exit 1
	fi
	# 0.08.9 and 0.8.9 would be one number, and the second of them no update.
	local n
	for n in "$major" "$minor" "$patch" "$beta"; do
		if [[ "$n" == 0?* ]]; then
			echo "::error::'$TAG' has no version code: a number in it begins with a zero." >&2
			exit 1
		fi
	done
	major=$((major)) minor=$((minor)) patch=$((patch)) beta=$((beta))
	if ((minor > 99 || patch > 99 || major > 2000)) || ((is_beta && (beta < 1 || beta > 98))); then
		echo "::error::'$TAG' has no version code: the major goes up to 2000, minor and patch up to 99, a beta from 1 to 98." >&2
		exit 1
	fi
	echo $((major * 1000000 + minor * 10000 + patch * 100 + beta))
}

# Env: TAG (the tag name). Needs a full clone with origin/main.
release_tag() {
	if ! [[ "$TAG" =~ $RELEASE_TAG_RE || "$TAG" =~ $BETA_TAG_RE ]]; then
		echo "::error::Release tags must be cria-vX.Y.Z or cria-vX.Y.Z-beta.N; got '$TAG'. Nothing is published."
		exit 1
	fi
	# A release has an Android app, and that needs a version code: a tag
	# without one is refused here, before anything of it is published.
	apk_version_code >/dev/null
	git show-ref --quiet refs/remotes/origin/main || {
		echo "::error::origin/main is missing; check out with fetch-depth: 0."
		exit 1
	}
	if ! git merge-base --is-ancestor "$TAG^{commit}" refs/remotes/origin/main; then
		echo "::error::$TAG is not on main. Tag a commit that has been merged to main."
		exit 1
	fi
}

# Env: TAG, plus GH_TOKEN and REPO. Run after the image is pushed: reads the live
# list of release tags on main, so a newer tag pushed meanwhile wins. Sets latest and
# minor (true|false): whether TAG is the highest release, and the highest patch
# of its X.Y; and beta, whether TAG is a beta, which is neither.
release_rank() {
	local all t status latest=true minor=true
	# A beta moves neither, whatever else is released.
	if [[ "$TAG" =~ $BETA_TAG_RE ]]; then
		echo "::notice::$TAG is a beta; X.Y and latest stay where they are."
		out latest false
		out minor false
		out beta true
		return 0
	fi
	out beta false
	all=$(gh api --paginate "repos/$REPO/git/matching-refs/tags/cria-v" --jq '.[].ref | ltrimstr("refs/tags/")')
	if ! grep -qxF "$TAG" <<<"$all"; then
		echo "::error::$TAG isn't among the repo's tags; leaving X.Y and latest alone."
		exit 1
	fi
	# Only a higher release tag on main can outrank TAG. release-tag already
	# checked TAG itself; tags not on main were rejected and don't count.
	for t in $(grep -E "$RELEASE_TAG_RE" <<<"$all" | sort -V | awk -v t="$TAG" 'f; $0 == t {f = 1}'); do
		status=$(gh api "repos/$REPO/compare/$t...main" --jq .status)
		case "$status" in
		ahead | identical) ;;
		behind | diverged) continue ;;
		*)
			echo "::error::Unexpected compare status '$status' for $t; leaving X.Y and latest alone."
			exit 1
			;;
		esac
		latest=false
		echo "::notice::$t is newer than $TAG; latest stays on it."
		if [[ "$t" == "${TAG%.*}."* ]]; then
			minor=false
			echo "::notice::$t is newer than $TAG; ${TAG%.*} stays on it."
		fi
	done
	out latest "$latest"
	out minor "$minor"
}

out() { echo "$1=$2" >>"${GITHUB_OUTPUT:-/dev/stdout}"; }

# Upstream's v* tags as local tags, for describe. Syncs don't push them to
# origin, so CI fetches them from upstream before naming a version.
fetch_upstream_tags() {
	git fetch --quiet --no-tags "$UPSTREAM_URL" '+refs/tags/v*:refs/tags/v*'
}

# Upstream's describe of a commit: upstream_version <commit> [--abbrev=0]
upstream_version() {
	git describe --tags --match 'v[0-9]*' --abbrev=10 "$@"
}

# Cria's describe of a commit, from well-formed release tags only:
# cria_version <commit> [--abbrev=0]
cria_version() {
	git describe --tags --match 'cria-v[0-9]*.[0-9]*.[0-9]*' --exclude 'cria-v*-*' --abbrev=10 "$@"
}

# Upstream's describe, with Cria's version as semver build metadata:
#   v2.8.0-604-g379529bc30+cria.0.1.0         a release
#   v2.8.0-607-gabcdef1234+cria.0.1.0-3-gab…  main, after a release
#   v2.8.0-604-g379529bc30+cria               before the first release
#   v2.8.0-650-g91b7fbe14a+cria.0.4.0-beta.1  a beta, built from its tag (TAG)
# Upstream's checks parse this as a version (dump restore, Vikunja-file import
# needs >= 0.20.1), which a bare Cria version like 0.1.0 would fail.
image_version() {
	local up cria
	up=$(upstream_version HEAD)
	# cria_version knows releases only: a beta is named by the tag it is built from.
	if [[ "${TAG:-}" =~ $BETA_TAG_RE ]]; then
		echo "$up+cria.${TAG#cria-v}"
		return 0
	fi
	if cria=$(cria_version HEAD 2>/dev/null); then
		echo "$up+cria.${cria#cria-v}"
	else
		echo "$up+cria"
	fi
}

case "${1:-}" in
site-data) site_data ;;
secrets) secrets ;;
upstream-sync) upstream_sync ;;
release-tag) release_tag ;;
apk-version-code) apk_version_code ;;
release-rank) release_rank ;;
image-version) image_version ;;
upstream-version) shift; upstream_version "$@" ;;
fetch-upstream-tags) fetch_upstream_tags ;;
cria-version) shift; cria_version "$@" ;;
*)
	echo "usage: $0 site-data|secrets|upstream-sync|release-tag|apk-version-code|release-rank|image-version|upstream-version|fetch-upstream-tags|cria-version" >&2
	exit 2
	;;
esac
