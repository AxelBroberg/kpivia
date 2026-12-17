# User guide tooling

The end-user guide is in `docs/user-guide/` (English) and `docs/user-guide/sv/` (Swedish) and `de/`, `fr/`, `nl/` (German, French, Dutch; these still use the English screenshots), published with the rest of the docs site. This folder holds what keeps it accurate: demo data, a screenshot generator and a check for missing images.

## Writing a page

Copy the template below into `docs/user-guide/<topic>.md` and `docs/user-guide/sv/<topic>.md`, then add the page name to `guideOrder` in `site/.vitepress/config.mts` if it should not be listed alphabetically.

````markdown
# <Task as the reader says it, e.g. "Share a dashboard">

<One or two sentences: what the reader gets done and when they need it.>

::: tip What you need
- <Account, role or permission required.>
:::

## <Do the task>

1. <Imperative step naming the button exactly as in the UI, in **bold**.>
2. <Next step.>

![<What the screenshot shows, as alt text>](images/en/<NN-name>.png)

## If something goes wrong

| What you see | What to do |
| --- | --- |
| <message> | <fix> |
````

Rules of the guide:

- Write for people who do not know SQL or Kpivia's internals; explain a term the first time or link to `concepts.md`.
- Organise by task, in the order the reader does things. One screenshot only where it saves searching the screen.
- Use the labels of the UI strings in `web/src/i18n/locales/` (English and Swedish), and say what to do when a button is missing (a missing permission).
- Every page exists in both languages with the same screenshots (`images/en/` and `images/sv/`).
- Do not put secrets, real customer data or real names in screenshots; they are taken from the demo data.

## Screenshots

Screenshots are never edited by hand. `screenshots.mjs` drives the real UI with Playwright against a server holding the demo shop (`demo.sql`, `analytics/models/orders.yaml`), in both languages, and writes `docs/user-guide/images/<lang>/NN-name.png`. Add a step there when a page needs a new screen; the numbered file name is what the page refers to.

```sh
# 1. A fresh PostgreSQL database for Kpivia, and one holding the demo shop.
createdb kpivia && createdb shop && psql shop -f scripts/user-guide/demo.sql

# 2. A fresh Kpivia (no administrator yet) built with the UI.
make build
export KPIVIA_DATABASE_URL='postgres://kpivia:kpivia@localhost:5432/kpivia?sslmode=disable' \
       KPIVIA_DATABASE_AUTO_MIGRATE=true KPIVIA_AUTH_COOKIE_SECURE=false \
       KPIVIA_PUBLIC_URL=http://127.0.0.1:8080 KPIVIA_DATA_DIR=$(mktemp -d) \   # uploads need a data directory
       KPIVIA_ENCRYPTION_KEYS=dev-insecure:a3BpdmlhLWRldmVsb3BtZW50LWtleS1ub3QtcHJvZCE=   # public dev key
# The extracts chapter needs extract storage too: add KPIVIA_EXTRACTS_DIR=$(mktemp -d). In a sandbox that cannot
# download DuckDB's httpfs extension also set KPIVIA_EXTRACTS_ENCRYPTION=mbedtls (screenshots only, not for production).
bin/kpivia serve &

# 3. Generate (browser: `cd site && pnpm exec playwright install chromium`,
#    or set CHROMIUM_PATH to an existing Chromium).
cd site && pnpm install --frozen-lockfile && cd ..
KPIVIA_BIN=$PWD/bin/kpivia node scripts/user-guide/screenshots.mjs
```

The database user for the demo data is `kpivia`/`kpivia` unless `DEMO_DB_*` variables say otherwise (see the top of `screenshots.mjs`). Run it against a fresh Kpivia database each time: the first screens show the first-run setup, and saved questions would otherwise be duplicated.

`functions.mjs` writes the formula function reference (`function-reference.md`, en and sv) from the running server's `GET /api/v1/grid/functions`; run it against the same server after a release that adds functions, and commit the result.

`check-images.mjs` runs in the Docs workflow and fails when a page refers to a missing screenshot, a screenshot is unused, or the Swedish guide lacks a page or image the English one has.
