import { resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { defineConfig } from "vitepress";

const siteDir = fileURLToPath(new URL("..", import.meta.url));

const github = "https://github.com/connerdouglass/lmux";

export default defineConfig({
  title: "lmux",
  description:
    "A programmable LLM gateway for local and cloud inference.",
  lang: "en-US",
  srcDir: "../docs",
  cleanUrls: true,
  lastUpdated: true,
  ignoreDeadLinks: false,

  srcExclude: [
    "**/test-cookbook.sh",
    "**/test_cookbook_mocks.py",
    "examples/**/*.conf",
  ],

  head: [
    ["link", { rel: "icon", href: "/favicon.svg", type: "image/svg+xml" }],
    [
      "meta",
      {
        property: "og:image",
        content: "https://lmux.sh/og-image.png",
      },
    ],
    ["meta", { property: "og:type", content: "website" }],
    ["meta", { name: "twitter:card", content: "summary_large_image" }],
  ],

  themeConfig: {
    logo: "/logo-mark.svg",
    siteTitle: "lmux",

    nav: [
      { text: "Docs", link: "/getting-started", activeMatch: "/(getting-started|cookbook|configuration|functions|api-compatibility|observability)/" },
      { text: "Cookbook", link: "/cookbook" },
      {
        text: "GitHub",
        link: github,
      },
    ],

    sidebar: [
      {
        text: "Introduction",
        items: [
          { text: "Home", link: "/" },
          { text: "Getting started", link: "/getting-started" },
        ],
      },
      {
        text: "Guides",
        items: [
          { text: "Inference routing cookbook", link: "/cookbook" },
        ],
      },
      {
        text: "Reference",
        items: [
          { text: "Configuration", link: "/configuration" },
          { text: "Builtin functions", link: "/functions" },
          { text: "API compatibility", link: "/api-compatibility" },
          { text: "Observability", link: "/observability" },
        ],
      },
    ],

    socialLinks: [{ icon: "github", link: github }],

    search: {
      provider: "local",
    },

    outline: {
      level: [2, 3],
      label: "On this page",
    },

    footer: {
      message: "Apache-2.0 Licensed",
      copyright: "lmux contributors",
    },
  },

  markdown: {
    theme: {
      light: "github-light",
      dark: "github-dark-dimmed",
    },
    languageAlias: {
      conf: "ini",
    },
  },

  sitemap: {
    hostname: "https://lmux.sh",
  },

  vite: {
    resolve: {
      alias: {
        vue: resolve(siteDir, "node_modules/vue"),
      },
    },
  },
});