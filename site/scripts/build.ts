// Writes the whole site into ./build: pages, hashed assets, sitemaps, robots and headers.
import { mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { dirname, extname, join } from "node:path";
import { COPY } from "../src/copy";
import { appIcon, page } from "../src/page";
import { fileOf, LANGS, ORIGIN, PAGES, PATHS, REPO, shareImage, UPDATED } from "../src/site";

const SITE = join(import.meta.dir, "..");
const read = (path: string) => readFileSync(join(SITE, path));

// Chrome styles an XML file with inline CSS of its own, so the sitemaps need a policy that allows it and its small arrows.
const SITEMAP_POLICY = `  ! Content-Security-Policy
  Content-Security-Policy: default-src 'none'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'`;
const HEADERS = `/*
  Strict-Transport-Security: max-age=31536000; includeSubDomains
  X-Content-Type-Options: nosniff
  X-Frame-Options: DENY
  Content-Security-Policy: default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'
  Referrer-Policy: strict-origin-when-cross-origin
  Permissions-Policy: camera=(), geolocation=(), microphone=(), payment=()

/assets/*
  Cache-Control: public, max-age=31536000, immutable

/sitemap.xml
${SITEMAP_POLICY}

/en/sitemap.xml
${SITEMAP_POLICY}
`;

/** The site in a few lines, for programs that read rather than look. */
const overview = () =>
    `# GoShare\n\n> ${COPY.en.pages.home.description}\n${LANGS.map(
        (lang) =>
            `\n## ${{ id: "Bahasa Indonesia", en: "English" }[lang]}\n\n${PAGES.map((k) => `- [${COPY[lang].pages[k].title}](${ORIGIN}${PATHS[k][lang]}): ${COPY[lang].pages[k].description}`).join("\n")}\n`,
    ).join("")}\n## Source\n\n- [GitHub](${REPO}): GPL-3.0\n`;

/** The whole site, as the path of each file and what is in it. */
export async function render(): Promise<Map<string, string | Uint8Array>> {
    const files = new Map<string, string | Uint8Array>();
    const served = new Map<string, string>();
    const publish = (name: string, data: string | Uint8Array) => {
        const ext = extname(name);
        const hash = new Bun.CryptoHasher("sha256").update(data).digest("hex").slice(0, 8);
        const path = `/assets/${name.slice(0, -ext.length)}.${hash}${ext}`;
        files.set(path, data);
        served.set(name, path);
    };
    const asset = (name: string) => {
        const path = served.get(name);
        if (!path) throw new Error(`No asset named ${name}`);
        return path;
    };
    for (const name of ["rubik.woff2", "receive.webp", "send.webp"]) publish(name, read(`src/assets/${name}`));
    publish("icon.svg", appIcon());
    publish("styles.css", read("src/styles.css").toString().replace("rubik.woff2", asset("rubik.woff2")));
    const bundle = await Bun.build({ entrypoints: [join(SITE, "src/main.js")], minify: true, target: "browser" });
    publish("main.js", await bundle.outputs[0].text());

    for (const lang of LANGS) {
        for (const key of PAGES) {
            files.set(fileOf(PATHS[key][lang]), page(key, lang, asset));
            files.set(shareImage(key, lang), read(`src/assets${shareImage(key, lang)}`));
        }
        files.set(`${PATHS.home[lang]}404.html`, page("lost", lang, asset));
        files.set(
            `${PATHS.home[lang]}sitemap.xml`,
            `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">${PAGES.map((k) => `<url><loc>${ORIGIN}${PATHS[k][lang]}</loc><lastmod>${UPDATED}</lastmod></url>`).join("")}</urlset>\n`,
        );
    }
    files.set("/llms.txt", overview());
    files.set("/robots.txt", `User-agent: *\nAllow: /\n\nSitemap: ${ORIGIN}/sitemap.xml\nSitemap: ${ORIGIN}/en/sitemap.xml\n`);
    files.set("/_headers", HEADERS);
    return files;
}

if (import.meta.main) {
    const out = join(SITE, "build");
    rmSync(out, { force: true, recursive: true });
    for (const [path, data] of await render()) {
        mkdirSync(dirname(join(out, path)), { recursive: true });
        writeFileSync(join(out, path), data);
    }
    console.log("Built ./build");
}
