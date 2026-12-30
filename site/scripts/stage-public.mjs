import { cpSync, mkdirSync, readdirSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const siteDir = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const docsDir = resolve(siteDir, "../docs");
const publicDir = resolve(docsDir, "public");
const examplesSrc = resolve(docsDir, "examples");
const examplesOut = resolve(publicDir, "examples");

mkdirSync(examplesOut, { recursive: true });

for (const name of readdirSync(examplesSrc)) {
  if (name.endsWith(".conf")) {
    cpSync(resolve(examplesSrc, name), resolve(examplesOut, name));
  }
}