import { spawn } from "node:child_process";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { chromium } from "playwright";

const siteDir = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const baseUrl = "http://127.0.0.1:4173";
const widths = [375, 768, 960, 1100, 1280, 1440];
const STACK_MAX = 1199;
const SIDE_BY_SIDE_MIN = 1200;
const CENTER_TOLERANCE_PX = 3;

function overlapsXY(a, b, gap = 0) {
  const x = a.right + gap > b.left && b.right + gap > a.left;
  const y = a.bottom + gap > b.top && b.bottom + gap > a.top;
  return x && y;
}

function centerX(box) {
  return (box.left + box.right) / 2;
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

    const data = await page.evaluate(() => {
      const rect = (sel) => {
        const el = document.querySelector(sel);
        if (!el) return null;
        const r = el.getBoundingClientRect();
        return { top: r.top, left: r.left, right: r.right, bottom: r.bottom };
      };
      const pre = document.querySelector(".VPHomeHero .hero-config-wrap pre");
      const wrap = document.querySelector(".VPHomeHero .hero-config-wrap");
      const preAlign = pre ? getComputedStyle(pre).textAlign : "";
      const wrapAlign = wrap ? getComputedStyle(wrap).textAlign : "";
      return {
        heading: rect(".VPHomeHero .heading"),
        name: rect(".VPHomeHero .name"),
        tagline: rect(".VPHomeHero .tagline"),
        card: rect(".VPHomeHero .hero-config-wrap pre"),
        actions: rect(".VPHomeHero .actions"),
        preAlign,
        wrapAlign,
      };
    });

    const { heading, name, tagline, card, actions, preAlign, wrapAlign } = data;

    if (!card || !heading) {
      errors.push(`${width}px: missing hero elements`);
      continue;
    }

    for (const [label, align] of [
      ["pre", preAlign],
      ["wrap", wrapAlign],
    ]) {
      if (align && align !== "left" && align !== "start") {
        errors.push(`${width}px: snippet ${label} text-align is ${align}, expected left`);
      }
    }

    if (tagline && overlapsXY(tagline, card, 8)) {
      errors.push(`${width}px: tagline overlaps config card`);
    }
    if (overlapsXY(heading, card, 8)) {
      errors.push(`${width}px: heading overlaps config card`);
    }

    const sideBySide = card.left >= heading.right + 16;

    if (width >= SIDE_BY_SIDE_MIN) {
      if (!sideBySide) {
        errors.push(
          `${width}px: expected text and config card side-by-side (card left ${Math.round(card.left)}, heading right ${Math.round(heading.right)})`,
        );
      }
    } else {
      if (actions && card.top < actions.bottom - 4) {
        errors.push(`${width}px: config card should sit below action buttons`);
      }
      if (sideBySide && card.left < heading.right) {
        errors.push(`${width}px: columns should stack, not sit side-by-side`);
      }

      const titleBlock = name ?? heading;
      const centers = [titleBlock, tagline, actions].filter(Boolean).map(centerX);
      if (centers.length >= 2) {
        const minC = Math.min(...centers);
        const maxC = Math.max(...centers);
        if (maxC - minC > CENTER_TOLERANCE_PX) {
          errors.push(
            `${width}px: hero text block misaligned (center spread ${(maxC - minC).toFixed(1)}px)`,
          );
        }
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