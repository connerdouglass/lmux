import { resolve } from "node:path";
import { fileURLToPath } from "node:url";
import type { HeadConfig } from "vitepress";
import { defineConfig } from "vitepress";
import lmuxGrammar from "./lmux.tmLanguage.json";

const siteDir = fileURLToPath(new URL("..", import.meta.url));
const siteOrigin = "https://lmux.sh";

const github = "https://github.com/connerdouglass/lmux";

function pageUrl(relativePath: string): string {
  if (relativePath === "index.md" || relativePath === "") {
    return `${siteOrigin}/`;
  }
  const slug = relativePath.replace(/\.md$/, "").replace(/\/index$/, "");
  return `${siteOrigin}/${slug}`;
}

export default defineConfig({
  title: "lmux",
  description:
    "lmux is a programmable LLM gateway. Route inference across your GPUs, local machines and cloud providers with a programmable configuration language.",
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
      "link",
      {
        rel: "icon",
        href: "/favicon-32.png",
        type: "image/png",
        sizes: "32x32",
      },
    ],
    [
      "link",
      {
        rel: "apple-touch-icon",
        href: "/apple-touch-icon.png",
        sizes: "180x180",
      },
    ],
    [
      "meta",
      {
        property: "og:image",
        content: `${siteOrigin}/og-image.png`,
      },
    ],
    ["meta", { property: "og:type", content: "website" }],
    ["meta", { name: "twitter:card", content: "summary_large_image" }],
  ],

  transformPageData(pageData) {
    const title =
      (typeof pageData.frontmatter.title === "string"
        ? pageData.frontmatter.title
        : undefined) ?? pageData.title;
    const description =
      typeof pageData.frontmatter.description === "string"
        ? pageData.frontmatter.description
        : "lmux is a programmable LLM gateway. Route inference across your GPUs, local machines and cloud providers.";
    const url = pageUrl(pageData.relativePath);
    const ogTitle =
      pageData.relativePath === "index.md"
        ? "lmux — Your AI infrastructure. One endpoint."
        : `${title} | lmux`;

    const head: HeadConfig[] = [
      ["link", { rel: "canonical", href: url }],
      ["meta", { property: "og:title", content: ogTitle }],
      ["meta", { property: "og:description", content: description }],
      ["meta", { property: "og:url", content: url }],
    ];

    pageData.frontmatter.head ??= [];
    pageData.frontmatter.head.push(...head);
  },

  themeConfig: {
    logo: {
      light: "/logo-light.svg",
      dark: "/logo-dark.svg",
      alt: "lmux",
    },
    siteTitle: false,

    nav: [
      {
        text: "Docs",
        link: "/getting-started",
        activeMatch:
          "/(getting-started|cookbook|configuration|functions|api-compatibility|observability|reload)/",
      },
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
          { text: "Hot reload", link: "/reload" },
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
    languages: [lmuxGrammar as never],
  },

  sitemap: {
    hostname: siteOrigin,
  },

  vite: {
    resolve: {
      alias: {
        vue: resolve(siteDir, "node_modules/vue"),
      },
    },
  },
});