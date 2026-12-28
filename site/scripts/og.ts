// Draws the share image of every page into src/assets/og. Run it after a title changed:
//   bun scripts/og.ts     (needs google-chrome and ffmpeg)
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { $ } from "bun";
import { COPY } from "../src/copy";
import { MARK } from "../src/page";
import { escape, LANGS, PAGES, shareImage } from "../src/site";

const SITE = join(import.meta.dir, "..");
const work = mkdtempSync(join(tmpdir(), "goshare-og-"));
mkdirSync(join(SITE, "src/assets/og"), { recursive: true });
const inline = (file: string, type: string) => `data:${type};base64,${readFileSync(join(SITE, "src/assets", file)).toString("base64")}`;
for (const lang of LANGS)
    for (const key of PAGES) {
        const t = COPY[lang];
        const title = { home: t.h1, install: t.install.title, help: t.help.title }[key];
        const html = `<meta charset="utf-8"><style>@font-face{font-family:R;src:url(${inline("rubik.woff2", "font/woff2")});font-weight:300 900}
body{margin:0;width:1200px;height:630px;background:#4fd1b5;font-family:R;color:#06251f;overflow:hidden;position:relative}
b{position:absolute;left:68px;top:56px;display:flex;align-items:center;gap:14px;font-size:38px;font-weight:600;letter-spacing:-.02em}svg{width:56px;height:56px}.plate{fill:#06251f}.sign{stroke:#4fd1b5}
h1{position:absolute;left:68px;bottom:64px;width:620px;margin:0;font-size:${title.length > 30 ? 68 : 96}px;line-height:1.02;letter-spacing:-.035em;font-weight:600;text-wrap:balance}
img{position:absolute;left:736px;top:70px;width:400px;border-radius:18px;box-shadow:0 30px 70px -20px #06251f99}</style><b>${MARK}GoShare</b><h1>${escape(title)}</h1><img src="${inline(key === "help" ? "send.webp" : "receive.webp", "image/webp")}">`;
        writeFileSync(join(work, "page.html"), html);
        await $`google-chrome --headless=new --user-data-dir=${work}/chrome --hide-scrollbars --window-size=1200,630 --screenshot=${work}/page.png file://${work}/page.html`.quiet();
        await $`ffmpeg -loglevel error -y -i ${work}/page.png -q:v 3 ${join(SITE, "src/assets", shareImage(key, lang))}`;
    }
rmSync(work, { force: true, recursive: true });
