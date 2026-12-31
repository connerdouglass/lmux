# lmux documentation site (lmux.sh)

Static site built with [VitePress](https://vitepress.dev/). Markdown source lives in [`../docs/`](../docs/). Static assets (favicon, OG image, staged `.conf` files) live under [`../docs/public/`](../docs/public/) because VitePress copies `srcDir/public` into the build output.

## Preview locally

```sh
cd site
npm ci
npm run dev
```

Open the URL shown in the terminal (default `http://localhost:5173`).

## Production build

Snippet validation runs `lmux validate` on `scripts/snippets/hero.conf` and the README config block. Build the binary from the repo root first (or set `LMUX_BIN`):

```sh
# from repo root
go build -o lmux ./cmd

cd site
npm ci
npm run build
```

`LMUX_BIN` overrides the default path (`../lmux` relative to the repo root).

Pull-request CI runs `npm run check:hero-layout` (Playwright against `vitepress preview`). To run it locally after a build:

```sh
npx playwright install chromium
npm run check:hero-layout
```

Output directory: `site/.vitepress/dist` (upload this folder to any static host).

Branding assets live under `docs/public/` (served as site root paths). The editable OG artwork source is `site/assets/og-image.svg`; export `docs/public/og-image.png` from it when the share card needs to change. Wordmark font credit: see `docs/public/FONT.txt`.