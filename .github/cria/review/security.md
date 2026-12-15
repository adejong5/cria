Do a security review of this pull request.

Check that data is handled correctly and that intrusion is prevented, following
established practice (OWASP Top 10, OWASP ASVS). Look for:

- Authentication and authorization: every route and query checks the user may see or
  change the data; no access across users, projects or shares; no IDOR.
- Injection: SQL (raw SQL and xorm conditions), command, path traversal, template,
  XSS in the frontends (`v-html`, unescaped Markdown), SSRF in outbound requests.
- Secrets and personal data: no keys, tokens or passwords in code, logs, errors or
  responses; no personal or site-specific data committed; sensitive fields kept out
  of API responses.
- Input validation and limits on API inputs, uploads and anything sent to AI or
  speech services; prompt injection where user text reaches a model.
- Session, token and cookie handling; CSRF; CORS.
- Cryptography: standard libraries, no home-made crypto, safe randomness.
- Dependencies, CI workflows and Docker images: pinned versions, least privilege,
  untrusted input in `run:` steps, secrets exposed to untrusted code.
- Migrations that could lose or expose data.
