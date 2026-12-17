#!/usr/bin/env node
// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Fails when a user guide page refers to a screenshot that does not exist, or
// when a screenshot is not used by any page, or when the Swedish guide lacks a
// page (or an image) that the English one has. Run in CI by the Docs workflow.
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const guide = join(dirname(fileURLToPath(import.meta.url)), "..", "..", "docs", "user-guide");
const problems = [];

const pages = (dir) => readdirSync(dir).filter((f) => f.endsWith(".md")).sort();
const images = (file) =>
  [...readFileSync(file, "utf8").matchAll(/!\[[^\]]*\]\(([^)\s]+)\)/g)].map((m) => m[1]).filter((u) => !/^https?:/.test(u));

const used = new Set();
// de, fr and nl reuse the English screenshots until localised ones are generated.
const translations = ["sv", "de", "fr", "nl"];
for (const [lang, dir] of [["en", guide], ...translations.map((l) => [l, join(guide, l)])]) {
  for (const page of pages(dir)) {
    const file = join(dir, page);
    for (const src of images(file)) {
      const target = resolve(dirname(file), src);
      used.add(target);
      if (!existsSync(target) || statSync(target).size === 0) {
        problems.push(`${relative(guide, file)}: missing screenshot ${src}`);
      }
      const shot = ["de", "fr", "nl"].includes(lang) ? "en" : lang;
      if (!src.includes(`images/${shot}/`)) problems.push(`${relative(guide, file)}: ${src} is not from images/${shot}/`);
    }
  }
}
for (const page of pages(guide)) {
  for (const l of translations) {
    if (!existsSync(join(guide, l, page))) problems.push(`${l}/${page}: missing translation`);
  }
}
for (const lang of ["en", "sv"]) {
  const dir = join(guide, "images", lang);
  if (!existsSync(dir)) continue;
  for (const f of readdirSync(dir)) {
    if (f.endsWith(".png") && !used.has(join(dir, f))) problems.push(`images/${lang}/${f}: not used by any page`);
  }
}
// Both languages must show the same screens.
const names = (dir) => pages(dir).flatMap((p) => images(join(dir, p)).map((s) => s.split("/").pop())).sort().join();
for (const l of ["sv", "de", "fr", "nl"]) {
  if (l === "sv") {
    if (names(guide) !== names(join(guide, "sv"))) problems.push("en and sv pages use different screenshot sets");
  } else if (names(guide) !== names(join(guide, l))) problems.push(`en and ${l} pages use different screenshot sets`);
}

if (problems.length) {
  console.error(problems.join("\n"));
  console.error("\nRegenerate screenshots with scripts/user-guide/screenshots.mjs (see scripts/user-guide/README.md).");
  process.exit(1);
}
console.log(`user guide: ${used.size} screenshots ok`);
