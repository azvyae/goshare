// Draws the share image of every page into src/assets/og. Run it after a title changed:
//   bun scripts/og.ts     [word in the address]     (needs google-chrome and ffmpeg)
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { $ } from "bun";
import { COPY } from "../src/copy";
import { GUIDES } from "../src/guides";
import { MARK } from "../src/page";
import { escape, LANGS, PAGES, PATHS, shareImage } from "../src/site";

const SITE = join(import.meta.dir, "..");
const work = mkdtempSync(join(tmpdir(), "goshare-og-"));
mkdirSync(join(SITE, "src/assets/og"), { recursive: true });
const inline = (file: string, type: string) => `data:${type};base64,${readFileSync(join(SITE, "src/assets", file)).toString("base64")}`;
const only = process.argv[2] ?? "";
const window = inline("receive.webp", "image/webp");
const [display, sans] = ["display", "sans"].map((name) => inline(`funnel-${name}.woff2`, "font/woff2"));
await Promise.all(
    LANGS.map(async (lang) => {
        const t = COPY[lang];
        const titles = { home: t.h1.join(" "), install: t.install.title, guides: t.guides.h1, help: t.help.title };
        const pages = [...PAGES.map((k) => [PATHS[k][lang], titles[k]]), ...GUIDES[lang].map((g) => [g.path, g.h1])];
        for (const [path, title] of pages) {
            if (!shareImage(path).includes(only)) continue;
            const html = `<meta charset="utf-8"><style>@font-face{font-family:D;src:url(${display});font-weight:300 800}@font-face{font-family:S;src:url(${sans});font-weight:300 800}
body{margin:0;width:1200px;height:630px;background:linear-gradient(90deg,#ffb787 62%,#4fd1b5 62%);font-family:D;color:#06251f;overflow:hidden;position:relative}
b{position:absolute;left:64px;top:54px;display:flex;align-items:center;gap:14px;font-size:40px;font-weight:700;letter-spacing:-.02em}svg{width:56px;height:56px}.plate{fill:#06251f}.sign{stroke:#4fd1b5}
h1{position:absolute;left:64px;bottom:58px;width:620px;margin:0;font-size:${title.length > 34 ? 72 : title.length > 22 ? 86 : 104}px;line-height:.98;letter-spacing:-.035em;font-weight:800;text-wrap:balance}
img{position:absolute;left:706px;top:84px;width:420px;border-radius:18px;box-shadow:0 30px 70px -20px #06251fb0}</style><b>${MARK}GoShare</b><h1>${escape(title)}</h1><img src="${window}">`;
            const file = join(work, lang);
            writeFileSync(`${file}.html`, html);
            await $`google-chrome --headless=new --user-data-dir=${file}-chrome --hide-scrollbars --window-size=1200,630 --screenshot=${file}.png file://${file}.html`.quiet();
            await $`ffmpeg -loglevel error -y -i ${file}.png -q:v 3 ${join(SITE, "src/assets", shareImage(path))}`;
        }
    }),
);
rmSync(work, { force: true, recursive: true });
