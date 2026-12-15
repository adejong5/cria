---
outline: 2
---

# Vikunja settings

<Status />

These are the settings Cria inherits from Vikunja. Cria's own settings live under `cria.*` and have [their own page](/self-hosting/cria-settings).

Set them in `config.yml`, or as environment variables. Every setting has an environment variable: `VIKUNJA_` followed by its path in capitals with underscores, so `service.publicurl` becomes `VIKUNJA_SERVICE_PUBLICURL`.

::: tip
This page is built from `config-raw.json` in the repo each time the docs are built, so it always matches the code.
:::

<!-- cria:config-reference -->
