import { readdirSync, readFileSync } from "node:fs";
import { basename, join } from "node:path";
import { defineConfig } from "vitepress";

// The site is built from ../docs (the single source of truth, readable on
// GitHub too) and ../api/openapi.yaml (rendered by Redocly into /api/).
const docs = join(import.meta.dirname, "..", "..", "docs");

// Sidebar entries for every Markdown file of a docs folder, titled by the
// file's first "# " heading, so new pages appear without editing this file.
function section(dir: string, text: string, first: string[] = [], overview = false, linkDir = dir) {
  const files = readdirSync(join(docs, dir)).filter((f) => f.endsWith(".md") && f !== "README.md");
  files.sort((a, b) => {
    const ia = first.indexOf(basename(a, ".md"));
    const ib = first.indexOf(basename(b, ".md"));
    return (ia < 0 ? 99 : ia) - (ib < 0 ? 99 : ib) || a.localeCompare(b);
  });
  const items = files.map((f) => {
    const title = readFileSync(join(docs, dir, f), "utf8").match(/^# (.+)$/m)?.[1] ?? basename(f, ".md");
    const name = basename(f, ".md");
    return { text: title, link: name === "index" ? `/${linkDir}/` : `/${linkDir}/${name}` };
  });
  if (overview) items.unshift({ text: "Overview", link: `/${dir}/` });
  return { text, collapsed: false, items };
}

// The user guide has its own sidebar (English at /user-guide/, Swedish at
// /user-guide/sv/, German, French and Dutch likewise) so end users never see the admin and developer pages.
const guideOrder = ["index", "signing-in", "getting-started", "concepts", "connecting-data", "uploading-files", "asking-questions", "sql-editor", "spreadsheet-analysis", "writing-formulas", "function-reference", "dashboards", "sharing", "reports-and-alerts", "extracts", "lineage", "data-apps"];
const userGuide = {
  en: [section("user-guide", "User guide", guideOrder)],
  sv: [section("user-guide/sv", "Användarguide", guideOrder, false, "/user-guide/sv")],
  de: [section("user-guide/de", "Benutzerhandbuch", guideOrder, false, "/user-guide/de")],
  fr: [section("user-guide/fr", "Guide de l’utilisateur", guideOrder, false, "/user-guide/fr")],
  nl: [section("user-guide/nl", "Gebruikersgids", guideOrder, false, "/user-guide/nl")],
};

const base = process.env.DOCS_BASE ?? "/";

export default defineConfig({
  title: "Kpivia",
  description: "Documentation for Kpivia, the self-hosted business intelligence platform",
  srcDir: "../docs",
  base,
  cleanUrls: true,
  lastUpdated: false,
  // Pages link to repository files outside docs/ (code, workflows, SECURITY.md);
  // those links work on GitHub and are not part of the site.
  ignoreDeadLinks: [/\.\.\/\.\.\//, /^\/api\//],
  // GitHub shows README.md as a folder page; the site serves it as index.
  rewrites: { "compliance/README.md": "compliance/index.md", "adr/README.md": "adr/index.md" },
  vite: {
    publicDir: join(import.meta.dirname, "..", "public"), // generated API reference
    // docs/ lives outside this package, so Markdown pages cannot find vue by
    // walking up from their own folder; point them at the copy installed here.
    resolve: {
      alias: [{ find: /^vue(\/|$)/, replacement: join(import.meta.dirname, "..", "node_modules", "vue") + "$1" }],
    },
  },
  markdown: {
    config(md) {
      // Inline code such as `{{user.attributes.region}}` must not be treated
      // as a Vue interpolation.
      const code = md.renderer.rules.code_inline!;
      md.renderer.rules.code_inline = (...args) => code(...args).replace("<code", "<code v-pre");
    },
  },
  themeConfig: {
    nav: [
      { text: "User guide", link: "/user-guide/", activeMatch: "/user-guide/" },
      { text: "Install", link: "/operations/install" },
      { text: "Administration", link: "/operations/authentication" },
      { text: "Compliance", link: "/compliance/" },
      { text: "API reference", link: "/api/", target: "_self" },
      { text: "GitHub", link: "https://github.com/AxelBroberg/kpivia" },
    ],
    sidebar: {
      "/user-guide/sv/": userGuide.sv,
      "/user-guide/de/": userGuide.de,
      "/user-guide/fr/": userGuide.fr,
      "/user-guide/nl/": userGuide.nl,
      "/user-guide/": userGuide.en,
      "/": [
      { text: "Overview", items: [
        { text: "Welcome", link: "/" },
        { text: "Architecture", link: "/architecture" },
        { text: "Security and compliance design", link: "/security-compliance" },
        { text: "Roadmap", link: "/roadmap" },
      ] },
      section("operations", "Operations", ["install", "kubernetes", "authentication", "permissions"]),
      section("semantic", "Semantic layer", ["models", "queries", "policies"]),
      section("compliance", "Compliance pack", ["hardening"], true),
      section("adr", "Architecture decisions", [], true),
      ],
    },
    search: { provider: "local" },
    editLink: {
      pattern: "https://github.com/AxelBroberg/kpivia/edit/main/docs/:path",
      text: "Edit this page on GitHub",
    },
    footer: { message: "Released under the AGPL-3.0-only licence.", copyright: "Kpivia" },
  },
});
