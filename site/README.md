# Documentation site

VitePress site published to GitHub Pages by `.github/workflows/docs.yml`. Content is `../docs` (plain Markdown, also readable on GitHub); the API reference is generated from `../api/openapi.yaml` by Redocly into `/api/`. The server does not depend on any of this.

```sh
cd site
pnpm install
pnpm dev          # live preview of the Markdown (API reference needs `pnpm api` once)
pnpm build        # API reference + site into .vitepress/dist; fails on broken links
```

New pages need no configuration: the sidebar lists every Markdown file of `docs/operations`, `docs/semantic`, `docs/compliance` and `docs/adr` by its first heading. Links to repository files outside `docs/` (code, workflows) are allowed and simply do not resolve on the site.

The end-user guide lives in `../docs/user-guide` (English, with translations in `sv/`, `de/`, `fr/` and `nl/`) and has its own sidebar. Its screenshots are generated, see `../scripts/user-guide/README.md`.
