# lmux documentation site (lmux.sh)

Static site built with [VitePress](https://vitepress.dev/). Markdown source lives in [`../docs/`](../docs/). Static assets (favicon, OG image, staged `.conf` files) live under [`../docs/public/`](../docs/public/) because VitePress copies `srcDir/public` into the build output.

## Preview locally

```sh
cd site
npm ci
npx playwright install chromium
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
npx playwright install chromium
npm run build
```

`LMUX_BIN` overrides the default path (`../lmux` relative to the repo root). The build also runs `check:hero-layout` against the production output (starts `vitepress preview` briefly).

Output directory: `site/.vitepress/dist` (upload this folder to any static host).

### Regenerate Open Graph image (manual)

The committed `docs/public/og-image.png` is not rebuilt in CI. After changing the hero snippet, optionally run:

```sh
pip install pillow
python3 site/scripts/render_og_image.py
```