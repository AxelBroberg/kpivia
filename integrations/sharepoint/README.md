# Kpivia SharePoint web part

An SPFx web part (`kpivia.sppkg`) that shows a Kpivia dashboard, question or KPI tile on a SharePoint page. It frames the Kpivia `/embed/` page and hands it an Entra token for your Kpivia API on request, so row and column policies apply per reader. Design: [ADR-0022](../../docs/adr/0022-microsoft-365-embedding.md). Administrator guide: [Microsoft 365 embedding](../../docs/operations/microsoft-365.md#sharepoint).

The package holds no tenant addresses, secrets or API permission requests; everything is set in the web part's property pane.

```sh
cd integrations/sharepoint   # Node 22 (the SPFx toolchain does not support newer majors)
npm install --ignore-scripts
npm test                     # address, filter and message handling
npm run package              # builds sharepoint/solution/kpivia.sppkg and checks its contents
```

Releases attach `kpivia.sppkg` as an asset.

## Dependencies and the lockfile

Direct dependencies are pinned to exact versions, install scripts are disabled (`.npmrc`) and nothing from the SPFx tree runs in the browser except the bundled web part. The SPFx build toolchain pulls in a large, old transitive tree that has open advisories in build-only tools (gulp, webpack loaders). A committed lockfile would make the repository-wide OSV scan fail on tools that never ship, so no lockfile is committed; the build runs in CI and in the release workflow only, and the shipped `.sppkg` contains only the web part's own code, which is checked by `scripts/check-package.mjs`.
