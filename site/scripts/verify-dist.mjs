import { existsSync, readFileSync, readdirSync, statSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const siteDir = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const distDir = resolve(siteDir, ".vitepress/dist");
const docsDir = resolve(siteDir, "../docs");

const requiredRoot = [
  "favicon.svg",
  "favicon-32.png",
  "apple-touch-icon.png",
  "og-image.png",
  "logo-light.svg",
  "logo-dark.svg",
];

const errors = [];

function resolveLocalTarget(fromHtmlFile, url) {
  const [pathOnly, hash] = url.split("#");
  if (!pathOnly || pathOnly === "/") {
    return { ok: true };
  }
  let target;
  if (pathOnly.startsWith("/")) {
    target = resolve(distDir, pathOnly.slice(1));
  } else {
    target = resolve(dirname(fromHtmlFile), pathOnly);
  }
  if (existsSync(target) && statSync(target).isDirectory()) {
    target = join(target, "index.html");
  } else if (!target.includes(".html") && !existsSync(target)) {
    if (existsSync(target + ".html")) target += ".html";
    else if (existsSync(join(target, "index.html")))
      target = join(target, "index.html");
  }
  if (!existsSync(target) || !statSync(target).isFile()) {
    return { ok: false, url, hash };
  }
  void hash;
  return { ok: true };
}

function checkPath(rel) {
  const filePath = resolve(distDir, rel.replace(/^\//, ""));
  if (!existsSync(filePath)) {
    errors.push(`missing file: /${rel.replace(/^\//, "")}`);
    return false;
  }
  return true;
}

for (const file of requiredRoot) {
  checkPath(file);
}

for (const name of readdirSync(resolve(docsDir, "examples"))) {
  if (name.endsWith(".conf")) {
    checkPath(`examples/${name}`);
  }
}

function walkHtml(dir) {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const p = join(dir, entry.name);
    if (entry.isDirectory()) walkHtml(p);
    else if (entry.name.endsWith(".html")) scanHtml(p, readFileSync(p, "utf8"));
  }
}

function scanHtml(htmlFile, html) {
  const attrRe = /\b(?:src|href)=["']([^"']+)["']/g;
  let m;
  while ((m = attrRe.exec(html)) !== null) {
    const url = m[1];
    if (
      url.startsWith("http://") ||
      url.startsWith("https://") ||
      url.startsWith("mailto:") ||
      url.startsWith("data:")
    ) {
      continue;
    }
    if (url.startsWith("#")) {
      continue;
    }
    const { ok, url: bad } = resolveLocalTarget(htmlFile, url);
    if (!ok) {
      errors.push(`broken reference in ${htmlFile.replace(distDir, "")}: ${bad}`);
    }
  }

  const assetRe =
    /\/(?:favicon\.svg|favicon-32\.png|apple-touch-icon\.png|og-image\.png|logo-light\.svg|logo-dark\.svg|examples\/[^"'\s]+\.conf)/g;
  let a;
  while ((a = assetRe.exec(html)) !== null) {
    checkPath(a[0]);
  }
}

walkHtml(distDir);

if (errors.length) {
  console.error("verify-dist failed:\n" + [...new Set(errors)].map((e) => `  - ${e}`).join("\n"));
  process.exit(1);
}

console.log("verify-dist: all required assets and local HTML references OK");