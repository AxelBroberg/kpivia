#!/usr/bin/env node
// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Generates the formula function reference of the user guide from the
// engine's own metadata (GET /api/v1/grid/functions), so it cannot drift from
// what the engine supports. Swedish descriptions come from the web UI's
// function help; functions without one keep the English text.
//
//   KPIVIA_URL=http://127.0.0.1:8080 KPIVIA_EMAIL=... KPIVIA_PASSWORD=... \
//   node scripts/user-guide/functions.mjs
//
// Without a server, KPIVIA_FUNCTIONS_JSON=<file> reads the same list from a file
// ({"functions": [...]}); the list is grid.Functions() of the Go package.
import { readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..", "..");
const base = process.env.KPIVIA_URL ?? "http://127.0.0.1:8080";
const email = process.env.KPIVIA_EMAIL ?? "alex@example.com";
const password = process.env.KPIVIA_PASSWORD ?? "demo-shop-explorers-2026";

let functions;
if (process.env.KPIVIA_FUNCTIONS_JSON) {
  ({ functions } = JSON.parse(readFileSync(process.env.KPIVIA_FUNCTIONS_JSON, "utf8")));
} else {
  const login = await fetch(`${base}/api/v1/auth/login`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ email, password }),
  });
  if (!login.ok) throw new Error(`sign-in failed: ${login.status}`);
  const cookie = login.headers.getSetCookie().map((c) => c.split(";")[0]).join("; ");
  const res = await fetch(`${base}/api/v1/grid/functions`, { headers: { cookie } });
  if (!res.ok) throw new Error(`functions: ${res.status}`);
  ({ functions } = await res.json());
}

const { localizeDocs } = await import(pathToFileURL(join(root, "web", "src", "grid", "function-help-sv.ts")).href);
const sv = new Map(
  localizeDocs(functions.map((f) => ({ name: f.name, description: f.summary })), "sv").map((d) => [d.name, d.description]),
);

const text = {
  en: {
    title: "Formula function reference",
    intro:
      "These are all functions you can use in the analysis grid's formula bar and in step dialogs. Names are not case-sensitive. Columns are written as `revenue`, or `[Net revenue]` when the name has spaces or symbols. See [Spreadsheet analysis](spreadsheet-analysis.md) for how formulas fit into an analysis.",
    note: "This page is generated from the function list of the running engine; do not edit it by hand.",
    example: "Example",
    cats: { aggregate: "Totals and groups", window: "Running totals and previous rows", math: "Math", text: "Text", date: "Dates", logic: "Logic", statistics: "Statistics", lookup: "Lookup", group: "Making groups", period: "Period calculations" },
  },
  sv: {
    title: "Funktionsreferens för formler",
    intro:
      "Här finns alla funktioner du kan använda i analysrutnätets formelfält och i stegdialogerna. Namnen är inte skiftlägeskänsliga. Kolumner skrivs `revenue`, eller `[Net revenue]` när namnet har mellanslag eller tecken. Se [Kalkylbladsanalys](spreadsheet-analysis.md) för hur formler passar in i en analys.",
    note: "Den här sidan genereras från den körande motorns funktionslista och ska inte redigeras för hand. Beskrivningar saknar ibland svensk text och visas då på engelska.",
    example: "Exempel",
    cats: { aggregate: "Summor och grupper", window: "Löpande summor och föregående rader", math: "Matematik", text: "Text", date: "Datum", logic: "Logik", statistics: "Statistik", lookup: "Uppslag", group: "Skapa grupper", period: "Periodberäkningar" },
  },
};

for (const lang of ["en", "sv"]) {
  const t = text[lang];
  const byCat = new Map();
  for (const f of functions) {
    if (!byCat.has(f.category)) byCat.set(f.category, []);
    byCat.get(f.category).push(f);
  }
  const lines = [`# ${t.title}`, "", t.intro, "", `::: info`, t.note, `:::`, ""];
  for (const [cat, fns] of [...byCat].sort((a, b) => a[0].localeCompare(b[0]))) {
    lines.push(`## ${t.cats[cat] ?? cat}`, "");
    for (const f of fns.sort((a, b) => a.name.localeCompare(b.name))) {
      const summary = lang === "sv" ? sv.get(f.name) ?? f.summary : f.summary;
      lines.push(`### ${f.name}`, "", `\`${f.signature}\``, "", summary, "");
      const ex = (f.examples ?? []).filter((e) => e.formula)[0];
      if (ex) lines.push(`${t.example}: \`${ex.formula}\``, "");
    }
  }
  const out = join(root, "docs", "user-guide", lang === "sv" ? "sv" : "", "function-reference.md");
  writeFileSync(out, lines.join("\n").replace(/\n{3,}/g, "\n\n"));
  console.log(out);
}
