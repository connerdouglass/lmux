import { execFileSync } from "node:child_process";
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const scriptDir = dirname(fileURLToPath(import.meta.url));
const repoRoot = resolve(scriptDir, "../..");
let lmuxBin = process.env.LMUX_BIN;
if (!lmuxBin) {
  const candidate = resolve(repoRoot, "lmux");
  if (existsSync(candidate)) {
    lmuxBin = candidate;
  } else {
    throw new Error(
      "LMUX_BIN not set and ./lmux not found; run `go build -o lmux ./cmd` from the repo root",
    );
  }
}
const heroConf = resolve(scriptDir, "snippets/hero.conf");

function extractReadmeConf() {
  const readme = readFileSync(resolve(repoRoot, "README.md"), "utf8");
  const match = readme.match(/```conf\n([\s\S]*?)```/);
  if (!match) throw new Error("README.md: no ```conf block found");
  return match[1];
}

function extractIndexPartial() {
  const index = readFileSync(resolve(repoRoot, "docs/index.md"), "utf8");
  const match = index.match(/```conf\n([\s\S]*?)```/);
  if (!match) return null;
  const partial = match[1].trim();
  if (partial.startsWith("upstream ")) return partial;
  return null;
}

function validate(label, contents) {
  const path = resolve(scriptDir, ".validate-tmp.conf");
  writeFileSync(path, contents);
  try {
    execFileSync(lmuxBin, ["validate", "--config", path], {
      cwd: repoRoot,
      stdio: "pipe",
      encoding: "utf8",
    });
    console.log(`validate-snippets: ${label} OK`);
  } catch (err) {
    const out = err.stdout?.toString?.() ?? err.stdout ?? "";
    const er = err.stderr?.toString?.() ?? err.stderr ?? "";
    throw new Error(`${label} failed:\n${out}\n${er}`);
  }
}

validate("hero.conf", readFileSync(heroConf, "utf8"));
validate("README.md", extractReadmeConf());

const indexPartial = extractIndexPartial();
if (indexPartial) {
  console.log("validate-snippets: docs/index.md partial snippet skipped (not a full config)");
}

console.log("validate-snippets: done");