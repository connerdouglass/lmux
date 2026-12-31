import { execSync, spawn } from "node:child_process";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { chromium } from "playwright";

const siteDir = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const previewPort = 43173;
const baseUrl = `http://127.0.0.1:${previewPort}`;
const widths = [360, 375, 768, 960, 1100, 1280, 1440, 1920];
const SIDE_BY_SIDE_MIN = 1200;
const CENTER_TOLERANCE_PX = 3;
const LEFT_ALIGN_TOLERANCE_PX = 3;
const DESKTOP_HEADLINE_MIN_PX = 40;

function overlapsXY(a, b, gap = 0) {
  const x = a.right + gap > b.left && b.right + gap > a.left;
  const y = a.bottom + gap > b.top && b.bottom + gap > a.top;
  return x && y;
}

function centerX(box) {
  return (box.left + box.right) / 2;
}

async function waitForServer(ms = 30000) {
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

try {
  execSync("pkill -f 'vitepress preview' || true", {
    shell: "/bin/bash",
    stdio: "ignore",
  });
} catch {
  /* none running */
}
await new Promise((r) => setTimeout(r, 500));

const preview = spawn(
  "npm",
  ["run", "preview", "--", "--host", "127.0.0.1", "--port", String(previewPort)],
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
    await page.waitForSelector(".VPHomeHero .heading .text");
    await page.waitForTimeout(500);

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
      const headline = document.querySelector(".VPHomeHero .heading .text");
      const headlineFontSize = headline
        ? parseFloat(getComputedStyle(headline).fontSize)
        : 0;
      const logoImg = [
        ...document.querySelectorAll(".VPHomeHero .hero-wordmark .hero-logo"),
      ].find((el) => getComputedStyle(el).display !== "none");
      const actionsRow =
        document.querySelector(".VPHomeHero .actions .action") ??
        document.querySelector(".VPHomeHero .actions");
      const preEl = document.querySelector(".VPHomeHero .hero-config-wrap pre");
      const preStyle = preEl ? getComputedStyle(preEl) : null;
      const headlineEl = document.querySelector(".VPHomeHero .heading .text");
      const headlineLineCount = headlineEl ? headlineEl.getClientRects().length : 0;
      return {
        main: rect(".VPHomeHero .main"),
        heading: rect(".VPHomeHero .heading"),
        wordmark: logoImg ? (() => {
          const r = logoImg.getBoundingClientRect();
          return { top: r.top, left: r.left, right: r.right, bottom: r.bottom };
        })() : null,
        headline: rect(".VPHomeHero .heading .text"),
        headlineFontSize,
        headlineLineCount,
        tagline: rect(".VPHomeHero .tagline"),
        card: rect(".VPHomeHero .hero-config-wrap pre"),
        actions: actionsRow ? rect(".VPHomeHero .actions") : null,
        preAlign,
        wrapAlign,
        preScrollWidth: preEl?.scrollWidth ?? 0,
        preClientWidth: preEl?.clientWidth ?? 0,
        prePadL: preStyle ? parseFloat(preStyle.paddingLeft) : 0,
        prePadR: preStyle ? parseFloat(preStyle.paddingRight) : 0,
      };
    });

    const {
      main,
      heading,
      wordmark,
      headline,
      headlineFontSize,
      headlineLineCount,
      tagline,
      card,
      actions,
      preAlign,
      wrapAlign,
      preScrollWidth,
      preClientWidth,
      prePadL,
      prePadR,
    } = data;

    if (!card || !heading || !wordmark || !headline || !main) {
      errors.push(`${width}px: missing hero elements`);
      continue;
    }

    if (width >= 960 && headlineFontSize < DESKTOP_HEADLINE_MIN_PX) {
      errors.push(
        `${width}px: headline font-size ${headlineFontSize}px, expected >= ${DESKTOP_HEADLINE_MIN_PX}px`,
      );
    }

    if (width <= 390 && headlineLineCount > 2) {
      errors.push(
        `${width}px: headline renders ${headlineLineCount} lines, expected at most 2`,
      );
    }

    if (width >= 1200 && preScrollWidth > preClientWidth + 1) {
      errors.push(
        `${width}px: hero config pre overflows (scroll ${preScrollWidth} > client ${preClientWidth})`,
      );
    }

    if (width >= 1200 && Math.abs(prePadL - prePadR) > 4) {
      errors.push(
        `${width}px: hero config pre horizontal padding asymmetric (L ${prePadL}px, R ${prePadR}px)`,
      );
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

    const sideBySide = card.left >= main.right + 16;

    if (width >= SIDE_BY_SIDE_MIN) {
      if (!sideBySide) {
        errors.push(
          `${width}px: expected text and config card side-by-side (card left ${Math.round(card.left)}, main right ${Math.round(main.right)})`,
        );
      }

      const lefts = [wordmark.left, headline.left, actions?.left].filter(
        (v) => v !== undefined,
      );
      if (lefts.length >= 2) {
        const minL = Math.min(...lefts);
        const maxL = Math.max(...lefts);
        if (maxL - minL > LEFT_ALIGN_TOLERANCE_PX) {
          errors.push(
            `${width}px: logo/headline/buttons left edges misaligned (spread ${(maxL - minL).toFixed(1)}px)`,
          );
        }
      }
    } else {
      if (actions && card.top < actions.bottom - 4) {
        errors.push(`${width}px: config card should sit below action buttons`);
      }
      if (sideBySide && card.left < heading.right) {
        errors.push(`${width}px: columns should stack, not sit side-by-side`);
      }

      const centers = [wordmark, headline, actions].filter(Boolean).map(centerX);
      if (centers.length >= 2) {
        const minC = Math.min(...centers);
        const maxC = Math.max(...centers);
        if (maxC - minC > CENTER_TOLERANCE_PX) {
          errors.push(
            `${width}px: logo/headline/buttons misaligned (center spread ${(maxC - minC).toFixed(1)}px)`,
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