import { spawn } from "node:child_process";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { chromium } from "playwright";

const siteDir = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const baseUrl = "http://127.0.0.1:4173";
const widths = [375, 960, 1024, 1280, 1440, 1920];

function overlapsXY(a, b, gap = 0) {
  const x =
    a.right + gap > b.left && b.right + gap > a.left;
  const y =
    a.bottom + gap > b.top && b.bottom + gap > a.top;
  return x && y;
}

function boxesFrom(page, selectors) {
  return page.evaluate((sels) => {
    const out = {};
    for (const [key, sel] of Object.entries(sels)) {
      const el = document.querySelector(sel);
      if (!el) {
        out[key] = null;
        continue;
      }
      const r = el.getBoundingClientRect();
      out[key] = { top: r.top, left: r.left, right: r.right, bottom: r.bottom };
    }
    return out;
  }, selectors);
}

async function waitForServer(ms = 15000) {
  const start = Date.now();
  while (Date.now() - start < ms) {
    try {
      const res = await fetch(baseUrl);
      if (res.ok) return;
    } catch {
      /* retry */
    }
    await new Promise((r) => setTimeout(r, 250));
  }
  throw new Error("preview server did not start");
}

const preview = spawn(
  "npm",
  ["run", "preview", "--", "--host", "127.0.0.1", "--port", "4173"],
  { cwd: siteDir, stdio: "ignore" },
);

const errors = [];

try {
  await waitForServer();
  const browser = await chromium.launch();
  const page = await browser.newPage();

  for (const width of widths) {
    await page.setViewportSize({ width, height: 900 });
    await page.goto(baseUrl + "/");
    await page.waitForSelector(".VPHomeHero .hero-config-wrap pre");
    await page.waitForTimeout(300);

    const scroll = await page.evaluate(() => ({
      doc: document.documentElement.scrollWidth,
      client: document.documentElement.clientWidth,
    }));
    if (scroll.doc > scroll.client + 1) {
      errors.push(
        `${width}px: horizontal page scroll (doc ${scroll.doc} > client ${scroll.client})`,
      );
    }

    const box = await boxesFrom(page, {
      heading: ".VPHomeHero .heading",
      tagline: ".VPHomeHero .tagline",
      card: ".VPHomeHero .hero-config-wrap pre",
      actions: ".VPHomeHero .actions",
    });

    if (!box.card || !box.heading) {
      errors.push(`${width}px: missing hero elements`);
      continue;
    }

    if (box.tagline && overlapsXY(box.tagline, box.card, 8)) {
      errors.push(`${width}px: tagline overlaps config card`);
    }
    if (overlapsXY(box.heading, box.card, 8)) {
      errors.push(`${width}px: heading overlaps config card`);
    }

    const sideBySide = box.card.left >= box.heading.right + 16;

    if (width >= 1200) {
      if (!sideBySide) {
        errors.push(
          `${width}px: expected text and config card side-by-side (card left ${Math.round(box.card.left)}, heading right ${Math.round(box.heading.right)})`,
        );
      }
    } else if (box.actions) {
      if (box.card.top < box.actions.bottom - 4) {
        errors.push(`${width}px: config card should sit below action buttons`);
      }
      if (sideBySide && box.card.left < box.heading.right) {
        errors.push(`${width}px: columns should stack, not sit side-by-side`);
      }
    }
  }

  await browser.close();
} finally {
  preview.kill("SIGTERM");
}

if (errors.length) {
  console.error("check-hero-layout failed:\n" + errors.map((e) => `  - ${e}`).join("\n"));
  process.exit(1);
}

console.log("check-hero-layout: OK at widths", widths.join(", "));