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
for (const [lang, dir] of [["en", guide], ["sv", join(guide, "sv")]]) {
  for (const page of pages(dir)) {
    const file = join(dir, page);
    for (const src of images(file)) {
      const target = resolve(dirname(file), src);
      used.add(target);
      if (!existsSync(target) || statSync(target).size === 0) {
        problems.push(`${relative(guide, file)}: missing screenshot ${src}`);
      }
      if (!src.includes(`images/${lang}/`)) problems.push(`${relative(guide, file)}: ${src} is not from images/${lang}/`);
    }
  }
}
for (const page of pages(guide)) {
  if (!existsSync(join(guide, "sv", page))) problems.push(`sv/${page}: missing Swedish translation`);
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
if (names(guide) !== names(join(guide, "sv"))) problems.push("en and sv pages use different screenshot sets");

if (problems.length) {
  console.error(problems.join("\n"));
  console.error("\nRegenerate screenshots with scripts/user-guide/screenshots.mjs (see scripts/user-guide/README.md).");
  process.exit(1);
}
console.log(`user guide: ${used.size} screenshots ok`);
