<!-- Title: a Conventional Commit (it becomes the squash commit), e.g. "feat(web): add store view". -->
<!-- Upstream sync? Title "chore: merge upstream vX.Y.Z (merge commit)" and merge with "Create a merge commit". -->

Closes #

## What and why


## Checklist

- [ ] New API routes are on `/api/v2` only; nothing added to or called on `/api/v1`
- [ ] No site-specific data (names, hostnames, addresses, hardware, store lists) in code, commits or this PR
- [ ] Migrations only create or change `cria_` tables
- [ ] Any new `// cria:` hook in an upstream file is listed in `CRIA.md`
- [ ] Screenshots attached for UI changes
