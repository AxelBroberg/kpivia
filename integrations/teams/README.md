# Kpivia for Microsoft Teams

The Teams app package: a personal tab with the person's dashboards and a channel or chat tab that shows one dashboard. The tabs are Kpivia's `/embed/` pages; the app only carries addresses and IDs, never secrets. Design: [ADR-0022](../../docs/adr/0022-microsoft-365-embedding.md). Administrator guide: [Microsoft 365 embedding](../../docs/operations/microsoft-365.md#teams).

```sh
node integrations/teams/scripts/build.mjs \
  --url https://bi.example.com \
  --app-id <a new GUID for the Teams app> \
  --client-id <Application (client) ID of the Entra app registration> \
  --out kpivia-teams.zip
```

The build fills `manifest.template.json`, validates it (Teams' upload rules, offline) and writes the zip with the icons. `node --test integrations/teams/lib.test.mjs` runs the tests; CI also validates the template.
