import { expect, test } from "bun:test";
import { render } from "../scripts/build";
import { COPY } from "../src/copy";
import { fileOf, LANGS, ORIGIN, PACKAGES, PAGES, PATHS, VERSION } from "../src/site";

const files = await render();
const read = (path: string) => String(files.get(path));
const pages = LANGS.flatMap((lang) => PAGES.map((key) => ({ lang, key, path: PATHS[key][lang], html: read(fileOf(PATHS[key][lang])) })));

test("every page has one heading, its own title, a description of the right length and both languages", () => {
    expect(new Set(pages.map((p) => /<title>(.+?)<\/title>/.exec(p.html)?.[1])).size).toBe(pages.length);
    for (const { lang, key, path, html } of pages) {
        expect(html.match(/<h1/g)?.length, path).toBe(1);
        const { title, description } = COPY[lang].pages[key];
        expect(title.length, path).toBeLessThanOrEqual(60);
        expect(description.length, path).toBeGreaterThan(100);
        expect(description.length, path).toBeLessThanOrEqual(160);
        expect(html).toContain(`<link rel="canonical" href="${ORIGIN}${path}">`);
        for (const l of LANGS) expect(html).toContain(`hreflang="${l}" href="${ORIGIN}${PATHS[key][l]}"`);
    }
});

test("every link and file inside the site exists", () => {
    for (const { path, html } of [...pages, ...LANGS.map((l) => ({ path: `404 ${l}`, html: read(`${PATHS.home[l]}404.html`) }))])
        for (const [, to] of html.matchAll(/(?:href|src)="(\/[^"#]*)"/g)) expect(files.has(to) || files.has(fileOf(to)), `${path} -> ${to}`).toBe(true);
    for (const { html } of pages) {
        const image = /og:image" content="([^"]+)"/.exec(html)?.[1] ?? "";
        expect(files.has(image.slice(ORIGIN.length))).toBe(true);
    }
});

test("nothing on a page breaks its own content policy", () => {
    for (const { path, html } of pages) {
        expect(html, path).not.toMatch(/ style=| on[a-z]+="|<style/);
        for (const [, kind] of html.matchAll(/<script([^>]*)>/g)) expect(kind).toMatch(/src="\/|ld\+json/);
    }
    const loose = read("/_headers").trim().split("\n\n").filter((block) => block.includes("unsafe"));
    expect(loose.map((block) => block.split("\n")[0])).toEqual(["/sitemap.xml", "/en/sitemap.xml"]);
});

test("the downloads are those of the version in VERSION, under the names the release job checks", async () => {
    const job = await Bun.file(`${import.meta.dir}/../../.github/workflows/ci.yml`).text();
    for (const link of Object.values(PACKAGES)) {
        expect(link).toContain(`/v${VERSION}/`);
        expect(job).toContain(`dist/${link.split("/").at(-1)?.replace(VERSION, "${GITHUB_REF_NAME#v}")}"`);
        for (const lang of LANGS) expect(read(fileOf(PATHS.install[lang]))).toContain(link);
    }
});

test("each language has its own sitemap, and robots.txt lists both", () => {
    for (const lang of LANGS) {
        const file = `${PATHS.home[lang]}sitemap.xml`;
        expect([...read(file).matchAll(/<loc>([^<]+)/g)].map((m) => m[1])).toEqual(PAGES.map((k) => ORIGIN + PATHS[k][lang]));
        expect(read("/robots.txt")).toContain(`Sitemap: ${ORIGIN}${file}\n`);
    }
});

test("no em dashes, and nothing left untranslated", () => {
    for (const lang of LANGS) expect(JSON.stringify(COPY[lang])).not.toMatch(/[—–]/);
    expect(COPY.en.help.items.length).toBe(COPY.id.help.items.length);
});
