Do a code standards review of this pull request.

Check that the change uses established practice to make performant, readable,
maintainable code. Look for:

- Correctness: logic errors, unhandled errors, nil and edge cases, races.
- Performance: N+1 queries, missing indexes on new query paths, unbounded loads or
  loops, needless work on hot paths, reactivity waste in Vue.
- Readability: clear names, small focused functions, no dead or duplicated code,
  comments that explain why where it isn't obvious.
- Project rules from `branch/CRIA.md` and `branch/AGENTS.md`: new API routes on
  `/api/v2` only; frontend API access through the generated client; Cria code in
  `pkg/cria/` and `web-next/`; hooks in upstream files marked `// cria:` and listed
  in CRIA.md; only `cria_`-prefixed tables, never changes to upstream tables;
  migrations that run on every supported database; Conventional Commits.
- Idiomatic Go and TypeScript: error wrapping, context use, types over `any`.
- Tests for new behaviour where the project has tests for similar code.
