import { readFileSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { createHighlighter } from "shiki";

const scriptDir = dirname(fileURLToPath(import.meta.url));
const siteDir = resolve(scriptDir, "..");
const snippetPath = resolve(scriptDir, "snippets/hero.conf");
const grammarPath = resolve(siteDir, ".vitepress/lmux.tmLanguage.json");
const outPath = resolve(siteDir, ".vitepress/theme/hero-snippet.html");

const code = readFileSync(snippetPath, "utf8").trimEnd();
const lmuxGrammar = JSON.parse(readFileSync(grammarPath, "utf8"));

const highlighter = await createHighlighter({
  themes: ["github-light", "github-dark-dimmed"],
  langs: [lmuxGrammar],
});

const html = highlighter.codeToHtml(code, {
  lang: "conf",
  themes: {
    light: "github-light",
    dark: "github-dark-dimmed",
  },
  defaultColor: false,
});

writeFileSync(outPath, html);