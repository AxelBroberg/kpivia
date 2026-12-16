#!/usr/bin/env node
// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Regenerates the screenshots of the user guide (docs/user-guide/images/<lang>/)
// from a running Kpivia server with the demo data loaded. See README.md.
//
//   KPIVIA_URL=http://127.0.0.1:8080 \
//   DEMO_DB_HOST=localhost DEMO_DB_USER=kpivia DEMO_DB_PASSWORD=kpivia \
//   node scripts/user-guide/screenshots.mjs
//
// The server must be fresh (no administrator yet) or already hold the
// administrator below. Everything else is created through the UI, so the
// script doubles as an end-to-end walk through the getting-started guide.
import { mkdirSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { createRequire } from "node:module";
import { execFileSync } from "node:child_process";

const here = dirname(fileURLToPath(import.meta.url));
const root = join(here, "..", "..");
// playwright is a dev dependency of the docs site.
const { chromium } = createRequire(join(root, "site", "package.json"))("playwright");

const base = process.env.KPIVIA_URL ?? "http://127.0.0.1:8080";
const out = join(root, "docs", "user-guide", "images");
const admin = { name: "Alex Demo", email: "alex@example.com", password: "demo-shop-explorers-2026" };
const db = {
  host: process.env.DEMO_DB_HOST ?? "localhost",
  port: process.env.DEMO_DB_PORT ?? "5432",
  database: process.env.DEMO_DB_NAME ?? "shop",
  user: process.env.DEMO_DB_USER ?? "kpivia",
  password: process.env.DEMO_DB_PASSWORD ?? "kpivia",
};
const sourceName = "Demo shop";
// Labels differ per language; the UI is driven through them.
const text = {
  en: { signIn: "Sign in", createAdmin: "Create administrator account", add: "Add data source", save: "Save question", run: "Run" },
  sv: {},
};

const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH || undefined });

async function newPage(lang, scheme = "light") {
  const context = await browser.newContext({
    viewport: { width: 1200, height: 860 },
    deviceScaleFactor: 1,
    colorScheme: scheme,
    locale: lang === "sv" ? "sv-SE" : "en-US",
    timezoneId: "Europe/Stockholm",
  });
  await context.addInitScript((l) => {
    localStorage.setItem("kpivia-language", l);
    localStorage.setItem("kpivia-theme", "light");
  }, lang);
  const page = await context.newPage();
  page.setDefaultTimeout(15000);
  return page;
}

async function shot(page, lang, name) {
  const dir = join(out, lang);
  mkdirSync(dir, { recursive: true });
  // Let animations and charts settle so the image is the same every run.
  await page.waitForTimeout(600);
  await page.screenshot({ path: join(dir, `${name}.png`) });
  console.log(`${lang}/${name}.png`);
}

async function signIn(page, lang) {
  await page.goto(`${base}/login`);
  await page.getByLabel(/^(Email|E-post)/).fill(admin.email);
  await page.getByLabel(/^(Password|Lösenord)/).first().fill(admin.password);
  await shot(page, lang, "02-sign-in");
  await page.locator("form button[type=submit]").click();
  await page.waitForURL(`${base}/`);
}

// 1. First run: the setup page, shown once per installation (Swedish first,
// because submitting the form in English ends the first-run state).
for (const lang of ["sv", "en"]) {
  const page = await newPage(lang);
  await page.goto(`${base}/`);
  await page.waitForLoadState("networkidle");
  if (page.url().includes("/setup")) {
    await page.locator("input[name=displayName]").fill(admin.name);
    await page.locator("input[name=email]").fill(admin.email);
    await page.locator("input[name=password]").fill(admin.password);
    await shot(page, lang, "01-setup");
    if (lang === "en") {
      await page.locator("form button[type=submit]").click();
      await page.waitForURL(`${base}/`);
    }
  }
  await page.context().close();
}

// LANGS=sv re-runs only one language against a server that already holds the demo content.
for (const lang of (process.env.LANGS ?? "en,sv").split(",")) {
  const page = await newPage(lang);
  await signIn(page, lang);
  await page.waitForSelector("text=/Online|Online/");
  await shot(page, lang, "03-home");

  // 2. Connect the demo database.
  await page.goto(`${base}/data-sources`);
  await page.waitForLoadState("networkidle");
  const exists = (await page.getByText(sourceName).count()) > 0;
  {
    await page.getByRole("button", { name: /Add data source|Lägg till datakälla/ }).first().click();
    const dialog = page.getByRole("dialog");
    await dialog.getByLabel(/^(Type|Typ)$/).selectOption({ value: "postgres" });
    await dialog.getByLabel(/^(Name|Namn)$/).fill(sourceName);
    await dialog.getByLabel(/^(Host|Värd)/).fill(db.host);
    await dialog.getByLabel(/^(Port)/).fill(db.port);
    await dialog.getByLabel(/^(Database|Databas)/).fill(db.database);
    await dialog.getByLabel(/^(Username|Användarnamn)/).fill(db.user);
    await dialog.getByLabel(/^(Password|Lösenord)/).fill(db.password);
    await dialog.getByLabel("TLS").selectOption("disable");
    await shot(page, lang, "04-add-data-source");
    if (exists) {
      await page.keyboard.press("Escape");
    } else {
      await dialog.locator("form button[type=submit], [data-slot=dialog-footer] button").last().click();
      await page.waitForURL(/data-sources\/[0-9a-f-]+/);
      await page.getByRole("button", { name: /Sync schema|Synka schema/ }).click();
      await page.waitForSelector("text=/\\d+ tables?|\\d+ tabeller?/", { timeout: 60000 });
      // Models describe the tables for the query builder.
      if (process.env.KPIVIA_BIN) {
        execFileSync(process.env.KPIVIA_BIN, ["models", "push", join(here, "analytics")], { stdio: "inherit" });
      }
    }
  }
  await page.goto(`${base}/data-sources`);
  await page.waitForLoadState("networkidle");
  await shot(page, lang, "05-data-sources");

  await page.getByText(sourceName).first().click();
  await page.waitForURL(/data-sources\/[0-9a-f-]+/);
  await page.getByRole("tab", { name: /Schema/ }).click();
  await page.waitForTimeout(500);
  await shot(page, lang, "06-schema");

  // 3. Ask a question with the query builder and save it.
  await page.goto(`${base}/explore`);
  await page.waitForLoadState("networkidle");
  await shot(page, lang, "07-explore");

  await page.goto(`${base}/explore/builder`);
  await page.getByLabel(/^Revenue$/).check();
  const group = page.getByLabel(/^(Add a grouping|Lägg till gruppering)/);
  await group.selectOption({ label: "Order date Orders" }).catch(() => group.selectOption({ index: 1 }));
  await page.waitForSelector("svg, canvas, table", { timeout: 30000 });
  await shot(page, lang, "08-query-builder");


  await page.getByRole("button", { name: /Save question|Spara fråga/ }).first().click();
  const save = page.getByRole("dialog");
  await save.getByLabel(/^(Name|Namn)$/).fill(lang === "sv" ? "Intäkter per månad" : "Revenue by month");
  await shot(page, lang, "09-save-question");
  if (lang === "en") {
    await save.getByRole("button", { name: /^Save question/ }).click();
    await page.waitForSelector("text=/Question .*saved|Question saved/");
  } else {
    await page.keyboard.press("Escape");
  }

  if (lang === "en") {
    // A second question for the dashboard chapter.
    await page.goto(`${base}/explore/builder`);
    await page.getByLabel(/^Revenue$/).check();
    const grouping = page.getByLabel(/^Add a grouping/);
    const channel = (await grouping.locator("option").allTextContents()).find((o) => o.startsWith("Sales channel"));
    await grouping.selectOption({ label: channel });
    await page.waitForSelector("svg, canvas, table", { timeout: 30000 });
    await page.getByRole("button", { name: /Save question/ }).first().click();
    await page.getByRole("dialog").getByLabel(/^Name$/).fill("Revenue by channel");
    await page.getByRole("dialog").getByRole("button", { name: /^Save question/ }).click();
    await page.waitForSelector("text=/Question saved/");
    await page.goto(`${base}/explore/builder`);
    await page.getByLabel(/^Revenue$/).check();
    await page.getByLabel(/^Add a grouping/).selectOption({ label: (await page.getByLabel(/^Add a grouping/).locator("option").allTextContents()).find((o) => o.startsWith("Order date")) });
    await page.waitForSelector("svg, canvas, table", { timeout: 30000 });
  }

  // Narrow it down: only orders from Sweden, best months first.
  await page.getByRole("button", { name: /Add a filter|Lägg till filter/ }).click();
  await page.getByLabel(/^(Field to filter on|Fält att filtrera på)$/).selectOption({ label: "Country" });
  await page.getByLabel(/^(Value for|Värde för) Country$/).fill("Sweden");
  await page.getByLabel(/^(Sort by|Sortera efter)$/).selectOption({ index: 1 });
  await page.waitForSelector("[data-sonner-toast]", { state: "detached" }).catch(() => {});
  await page.waitForTimeout(800);
  await shot(page, lang, "12-builder-filter");

  // 4. The same data with SQL.
  await page.goto(`${base}/explore/sql`);
  await page.waitForLoadState("networkidle");
  const sql = "SELECT channel, round(sum(amount), 0) AS revenue\nFROM shop.orders\nWHERE status <> 'returned'\nGROUP BY channel\nORDER BY revenue DESC";
  await page.locator(".cm-content").click();
  await page.keyboard.press("Control+A");
  await page.keyboard.insertText(sql);
  await page.getByRole("button", { name: /^(Run|Kör)$/ }).click();
  await page.waitForSelector("text=/\\d+ rows? in|\\d+ rader? på|\\d+ ms/", { timeout: 30000 });
  await page.keyboard.press("Escape"); // close the autocomplete popup
  await shot(page, lang, "10-sql-editor");

  // Variables: {{name}} becomes an input next to the editor.
  const withVar = "SELECT channel, round(sum(amount), 0) AS revenue\nFROM shop.orders\nWHERE country = {{country}}\nGROUP BY channel\nORDER BY revenue DESC";
  await page.locator(".cm-content").click();
  await page.keyboard.press("Control+A");
  await page.keyboard.insertText(withVar);
  await page.keyboard.press("Escape");
  await page.locator("#param-country").fill("Norway");
  await page.getByRole("button", { name: /^(Run|Kör)$/ }).click();
  await page.waitForSelector("text=/\\d+ rows? in|\\d+ rader? på/", { timeout: 30000 });
  await shot(page, lang, "13-sql-variables");
  await page.getByRole("tab", { name: /^(History|Historik)$/ }).click();
  await page.waitForTimeout(500);
  await shot(page, lang, "14-sql-history");

  // 5. Find the saved question again.
  await page.goto(`${base}/collections`);
  await page.waitForLoadState("networkidle");
  await shot(page, lang, "11-collections");

  // 6. Upload a file. The server needs KPIVIA_DATA_DIR for uploads.
  await page.goto(`${base}/data-sources`);
  await page.waitForLoadState("networkidle");
  const uploadName = "Uploaded files";
  const haveUploads = (await page.getByText(uploadName, { exact: true }).count()) > 0;
  await page.getByRole("button", { name: /Add data source|Lägg till datakälla/ }).first().click();
  const udialog = page.getByRole("dialog");
  await udialog.getByLabel(/^(Type|Typ)$/).selectOption({ value: "uploads" });
  await udialog.getByLabel(/^(Name|Namn)$/).fill(uploadName);
  await shot(page, lang, "15-upload-source");
  if (haveUploads) {
    await page.keyboard.press("Escape");
    await page.getByText(uploadName, { exact: true }).first().click();
  } else {
    await udialog.getByRole("button", { name: /Add data source|Lägg till datakälla/ }).click();
  }
  await page.waitForURL(/data-sources\/[0-9a-f-]+/);
  await page.locator("input[type=file]").setInputFiles(join(here, "demo", "customers.csv"));
  await page.getByRole("button", { name: /^(Preview|Förhandsvisa)$/ }).click();
  await page.waitForSelector("text=/Nordic|Customer 1/");
  await shot(page, lang, "16-upload-preview");
  if (!haveUploads) {
    await page.getByRole("button", { name: /^(Upload|Ladda upp)$/ }).click();
    await page.waitForSelector("text=/customers/ >> nth=1");
  }
  await page.waitForTimeout(500);
  await shot(page, lang, "17-uploaded-tables");

  // 7. The analysis grid: a spreadsheet-like view with steps.
  await page.goto(`${base}/analysis`);
  await page.waitForLoadState("networkidle");
  await page.getByRole("checkbox", { name: /^Country/ }).check();
  await page.getByRole("checkbox", { name: /^Sales channel/ }).check();
  await page.getByRole("checkbox", { name: /^Revenue/ }).check();
  await page.getByRole("checkbox", { name: /^Orders\s+Orders/ }).check();
  await shot(page, lang, "18-analysis-start");
  await page.getByRole("button", { name: /^(Open in the grid|Öppna i rutnätet)/ }).click();
  await page.waitForSelector("[role=columnheader], th");
  await page.waitForTimeout(800);
  await shot(page, lang, "19-analysis-grid");

  // Pivot: countries down the side, channels across the top.
  await page.getByRole("button", { name: /^(Pivot|Pivot)/ }).first().click();
  const pivot = page.getByRole("dialog");
  await pivot.locator("select").nth(1).selectOption({ label: "orders.channel" }).catch(() => {});
  await shot(page, lang, "20-pivot-dialog");
  await pivot.getByRole("button", { name: /^(Add step|Lägg till steg)/ }).click();
  await page.waitForTimeout(1200);
  await shot(page, lang, "21-pivot-result");
  await page.getByRole("button", { name: /^(Undo|Ångra)/ }).click();

  // Group and sum by country, then a share-of-total column.
  await page.getByRole("button", { name: /^(Group and sum|Gruppera och summera)/ }).first().click();
  const groupDlg = page.getByRole("dialog");
  await groupDlg.getByRole("checkbox", { name: "orders.country" }).check();
  await shot(page, lang, "22-group-sum");
  await groupDlg.getByRole("button", { name: /^(Add step|Lägg till steg)/ }).click();
  await page.waitForTimeout(1000);
  await page.getByPlaceholder(/^(Column name|Kolumnnamn)/).fill(lang === "sv" ? "Andel" : "Share");
  await page.locator("input[placeholder^=\"Type a formula\"], input[placeholder^=\"Skriv en formel\"]").fill(lang === "sv" ? "[Summa orders.revenue] / SUM([Summa orders.revenue])" : "[Sum orders.revenue] / SUM([Sum orders.revenue])");
  await page.waitForTimeout(600);
  await shot(page, lang, "23-formula");
  await page.keyboard.press("Enter");
  await page.waitForTimeout(1000);
  await page.waitForTimeout(600);
  await shot(page, lang, "24-analysis-steps");

  // Save it (once) so that it can be opened again.
  await page.getByRole("button", { name: /^(Save|Spara)$/ }).first().click();
  const saveAnalysis = page.getByRole("dialog");
  await saveAnalysis.getByLabel(/^(Name|Namn)$/).fill(lang === "sv" ? "Intäkter per land" : "Revenue by country");
  await shot(page, lang, "25-save-analysis");
  if (lang === "en") {
    await saveAnalysis.getByRole("button", { name: /^Save/ }).last().click();
    await page.waitForSelector("text=/Analysis saved/");
  } else {
    await page.keyboard.press("Escape");
  }


  // 8. Dashboards. The viewport is wider so that cards sit side by side.
  await page.setViewportSize({ width: 1400, height: 900 });
  await page.goto(`${base}/dashboards`);
  await page.waitForLoadState("networkidle");
  await page.waitForTimeout(1000);
  await page.getByRole("button", { name: /^(New dashboard|Ny instrumentpanel)/ }).first().click();
  const newDash = page.getByRole("dialog");
  await newDash.getByLabel(/^(Name|Namn)$/).fill("Shop overview");
  await shot(page, lang, "30-new-dashboard");
  let dashboardUrl;
  if (lang === "en") {
    await newDash.getByRole("button", { name: /^New dashboard/ }).click();
    await page.waitForURL(/dashboards\/[0-9a-f-]+/);
    dashboardUrl = page.url().split("?")[0];
    for (const q of ["Revenue by month", "Revenue by channel"]) {
      await page.getByRole("button", { name: /^Add card/ }).click();
      await page.getByRole("menuitem", { name: /Question card/ }).click();
      await page.getByRole("dialog").getByRole("button", { name: q }).click();
      await page.waitForTimeout(800);
    }
    await page.getByRole("button", { name: /^Add card/ }).click();
    await page.getByRole("menuitem", { name: /Text card/ }).click();
    await page.waitForTimeout(500);
    // Put the second chart next to the first by dragging its handle.
    const handles = page.locator('[aria-label="Move card"], [title="Move card"]');
    const first = await handles.nth(0).boundingBox();
    const second = await handles.nth(1).boundingBox();
    await page.mouse.move(second.x + 4, second.y + 4);
    await page.mouse.down();
    await page.mouse.move(second.x + 200, second.y - 100, { steps: 10 });
    await page.mouse.move(first.x + 640, first.y + 4, { steps: 10 });
    await page.mouse.up();
    await page.waitForTimeout(600);
    await page.getByRole("button", { name: "Edit text" }).first().click();
    await page.getByRole("dialog").locator("textarea").fill("**Shop overview.** Revenue is the sum of all order amounts. Use the filter above to look at one country.");
    await page.getByRole("dialog").getByRole("button", { name: /^Apply/ }).click();
    await page.waitForTimeout(500);
    await page.getByRole("button", { name: /^Edit filters/ }).click();
    await page.getByRole("dialog").getByRole("button", { name: /^Add filter/ }).click();
    await page.getByRole("dialog").getByLabel(/^Name$/).fill("Country");
    await page.getByRole("dialog").getByRole("button", { name: /^Add model/ }).click();
    await page.waitForTimeout(400);
    const selects = page.getByRole("dialog").locator("select");
    const n = await selects.count();
    await selects.nth(n - 2).selectOption({ index: 1 });
    await page.waitForTimeout(300);
    const fieldSel = page.getByRole("dialog").locator("select").nth(n - 1);
    const country = (await fieldSel.locator("option").allTextContents()).find((o) => o === "orders.country");
    await fieldSel.selectOption({ label: country });
    await shot(page, lang, "32-dashboard-filter");
    await page.getByRole("dialog").getByRole("button", { name: /^Save filter/ }).click();
    await page.getByRole("dialog").getByRole("button", { name: /^Done/ }).click();
    await shot(page, lang, "31-dashboard-edit");
    await page.getByRole("button", { name: /^Save$/ }).click();
    await page.waitForSelector("text=/Dashboard saved/");
  } else {
    await page.keyboard.press("Escape");
    await page.goto(`${base}/dashboards`);
    await page.getByRole("link", { name: "Shop overview" }).first().click();
    await page.waitForURL(/dashboards\/[0-9a-f-]+/);
    dashboardUrl = page.url().split("?")[0];
    await page.goto(`${dashboardUrl}?edit=true`);
    await page.waitForTimeout(1500);
    await shot(page, lang, "31-dashboard-edit");
    await page.getByRole("button", { name: /^(Edit filters|Redigera filter)/ }).click();
    await page.waitForTimeout(500);
    await shot(page, lang, "32-dashboard-filter");
    await page.keyboard.press("Escape");
  }
  // The finished dashboard, with the filter bar.
  await page.goto(dashboardUrl);
  await page.waitForLoadState("networkidle");
  await page.waitForTimeout(1500);
  await shot(page, lang, "33-dashboard-view");
  await page.getByRole("button", { name: /^(Share|Dela)$/ }).first().click();
  await page.waitForTimeout(600);
  await shot(page, lang, "34-share-dashboard");
  await page.keyboard.press("Escape");
  await page.goto(`${base}/dashboards`);
  await page.waitForLoadState("networkidle");
  await shot(page, lang, "30-dashboards");

  // 9. Reports and alerts.
  await page.setViewportSize({ width: 1200, height: 1000 });
  await page.goto(`${base}/schedules`);
  await page.waitForLoadState("networkidle");
  await page.getByRole("button", { name: /^(New report|Ny rapport)/ }).first().click();
  const report = page.getByRole("dialog");
  await report.getByLabel(/^(Name|Namn)$/).fill(lang === "sv" ? "Måndagens intäkter" : "Monday revenue");
  await report.locator("select").nth(0).selectOption({ label: "Revenue by channel" });
  await report.getByLabel(/^(Schedule|Schema)$/).selectOption({ index: 2 });
  await report.getByLabel(/^(Time zone|Tidszon)$/).selectOption("Europe/Stockholm");
  await report.locator("select").filter({ hasText: /Alex Demo/ }).selectOption({ index: 1 });
  await report.getByRole("button", { name: /^(Add recipient|Lägg till mottagare)/ }).click();
  await shot(page, lang, "40-new-report");
  if (lang === "en") {
    await report.getByRole("button", { name: /^Save/ }).click();
    await page.waitForSelector("text=/Saved report/");
  } else {
    await page.keyboard.press("Escape");
  }
  await page.waitForTimeout(800);
  await shot(page, lang, "41-reports");

  await page.getByRole("tab", { name: /^(Alerts|Larm)/ }).click();
  await page.getByRole("button", { name: /^(New alert|Nytt larm)/ }).first().click();
  const alert = page.getByRole("dialog");
  await alert.getByLabel(/^(Name|Namn)$/).fill(lang === "sv" ? "Låga intäkter" : "Low revenue");
  await alert.locator("select").nth(0).selectOption({ label: "Revenue by channel" });
  await alert.getByLabel(/^(Column|Kolumn)$/).fill("orders.revenue");
  await alert.getByLabel(/^(Aggregate|Aggregering)$/).selectOption({ index: 1 });
  await alert.getByLabel(/^(Operator)$/).selectOption({ index: 2 });
  await alert.getByLabel(/^(Value|Värde)$/).fill("150000");
  await alert.locator("select").filter({ hasText: /Alex Demo/ }).selectOption({ index: 1 });
  await alert.getByRole("button", { name: /^(Add recipient|Lägg till mottagare)/ }).click();
  await shot(page, lang, "42-new-alert");
  if (lang === "en") {
    await alert.getByRole("button", { name: /^Save/ }).click();
    await page.waitForSelector("text=/Saved alert/");
  } else {
    await page.keyboard.press("Escape");
  }
  await page.waitForTimeout(800);
  await shot(page, lang, "43-alerts");


  // 10. Extracts: fast copies of a model (needs KPIVIA_EXTRACTS_DIR on the server).
  await page.setViewportSize({ width: 1200, height: 900 });
  await page.goto(`${base}/extracts`);
  await page.waitForLoadState("networkidle");
  await page.getByRole("button", { name: /^(New extract|Nytt extrakt)/ }).first().click();
  const ext = page.getByRole("dialog");
  await ext.locator("select[name=sourceKind]").selectOption({ index: 1 });
  await page.waitForTimeout(400);
  await ext.locator("input[name=name]").fill(lang === "sv" ? "Ordrar, timkopia" : "Orders hourly copy");
  await ext.locator("select").nth(1).selectOption({ index: 1 });
  await ext.locator("input[name=cron]").fill("0 * * * *");
  await ext.locator("input[name=timezone]").fill("Europe/Stockholm");
  await ext.locator("input[name=maxStalenessMinutes]").fill("120");
  await shot(page, lang, "50-new-extract");
  if (lang === "en") {
    await ext.locator("button[type=submit], [data-slot=dialog-footer] button").last().click();
    await page.getByRole("button", { name: /Refresh Orders hourly copy now/ }).click();
    await page.waitForSelector("text=/1,500 rows/", { timeout: 60000 });
    await page.waitForSelector("[data-sonner-toast]", { state: "detached" }).catch(() => {});
  } else {
    await page.keyboard.press("Escape");
  }
  await page.waitForTimeout(800);
  await shot(page, lang, "51-extracts");

  // Let queries use the extract while it is fresh enough.
  await page.goto(`${base}/data-sources`);
  await page.getByRole("link", { name: "Demo shop" }).first().click();
  await page.getByRole("tab", { name: /^(Settings|Inställningar)$/ }).click();
  await page.waitForTimeout(600);
  if (lang === "en") {
    await page.locator("select").last().selectOption({ label: "Auto" });
    await page.waitForSelector("text=/Extract mode saved/");
    await page.waitForSelector("[data-sonner-toast]", { state: "detached" }).catch(() => {});
  }
  await page.locator("select").last().scrollIntoViewIfNeeded();
  await page.waitForTimeout(500);
  await shot(page, lang, "52-extract-mode");

  // The result says when it came from an extract.
  await page.goto(`${base}/explore/builder`);
  await page.getByLabel(/^Revenue$/).check();
  const g2 = page.getByLabel(/^(Add a grouping|Lägg till gruppering)/);
  await g2.selectOption({ label: (await g2.locator("option").allTextContents()).find((o) => o.startsWith("Order date")) });
  await page.waitForSelector("svg, canvas, table", { timeout: 30000 });
  await page.waitForTimeout(1000);
  await shot(page, lang, "53-extract-freshness");

  await page.context().close();
}

await browser.close();
