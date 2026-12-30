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

```sh
cd site
npm ci
npm run build
```

Output directory: `site/.vitepress/dist` (upload this folder to any static host).