import { expect, test } from "bun:test";
import { render } from "../scripts/build";
import { COPY } from "../src/copy";
import { GUIDES } from "../src/guides";
import { COMMANDS, fileOf, LANGS, ORIGIN, PACKAGES, PAGES, PATHS, VERSION } from "../src/site";

const files = await render();
const read = (path: string) => String(files.get(path));
const pages = LANGS.flatMap((lang) => [
    ...PAGES.map((key) => ({ lang, path: PATHS[key][lang] as string, twin: PATHS[key][lang === "id" ? "en" : "id"] as string | undefined, ...COPY[lang].pages[key] })),
    ...GUIDES[lang].map((g) => ({ lang, path: g.path, twin: g.pair, title: g.title, description: g.description })),
]).map((p) => ({ ...p, html: read(fileOf(p.path)) }));

test("every page has one heading, its own title and description, and names its twin when it has one", () => {
    for (const key of ["title", "description"] as const) expect(new Set(pages.map((p) => p[key])).size).toBe(pages.length);
    for (const { lang, path, twin, title, description, html } of pages) {
        expect(html.match(/<h1/g)?.length, path).toBe(1);
        expect(title.length, path).toBeLessThanOrEqual(60);
        expect(description.length, path).toBeGreaterThanOrEqual(120);
        expect(description.length, path).toBeLessThanOrEqual(160);
        expect(html).toContain(`<link rel="canonical" href="${ORIGIN}${path}">`);
        expect(html.includes("hreflang=\"x-default\""), path).toBe(Boolean(twin));
        if (!twin) continue;
        expect(html).toContain(`hreflang="${lang}" href="${ORIGIN}${path}"`);
        const back = pages.find((p) => p.path === twin);
        expect(back?.twin, `${twin} does not point back to ${path}`).toBe(path);
    }
});

test("each language has ten guides of its own, and every one is linked from the list and another guide", () => {
    for (const lang of LANGS) {
        expect(GUIDES[lang].length).toBe(10);
        const list = read(fileOf(PATHS.guides[lang]));
        for (const g of GUIDES[lang]) {
            expect(list).toContain(`href="${g.path}"`);
            expect(GUIDES[lang].some((other) => other.next.includes(g.slug)), `${g.path} is nobody's next`).toBe(true);
            expect(g.body.split(/\s+/).length, g.path).toBeGreaterThan(300);
        }
    }
});

test("the bar on every page has Ko-fi, GitHub and the other language", () => {
    for (const { lang, path, html } of pages) {
        const bar = /<header.+?<\/header>/s.exec(html)?.[0] ?? "";
        for (const part of ["https://ko-fi.com/azvyae", "https://github.com/azvyae/goshare", `hreflang="${lang === "id" ? "en" : "id"}"`]) expect(bar, path).toContain(part);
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

test("the download button offers every system, and the install page says how to install each", () => {
    for (const lang of LANGS) {
        for (const key of ["home", "install"] as const) {
            const pick = /<div class="pick".+?<\/ul>/s.exec(read(fileOf(PATHS[key][lang])))?.[0] ?? "";
            for (const [kind, link] of Object.entries(PACKAGES)) expect(pick).toContain(`href="${key === "install" ? link : `${PATHS.install[lang]}#${kind}`}" data-kind="${kind}"`);
        }
        for (const [kind, command] of Object.entries(COMMANDS)) expect(read(fileOf(PATHS.install[lang]))).toMatch(new RegExp(`data-run="${kind}".+?data-copy="${command.replace(/[.+]/g, "\\$&")}"`, "s"));
        expect(read(fileOf(PATHS.install[lang]))).toMatch(/data-run="windows".+?<ol><li>.*?GoShare-[\d.]+-setup\.exe/s);
    }
});

test("each language has its own sitemap, and robots.txt lists both", () => {
    for (const lang of LANGS) {
        const file = `${PATHS.home[lang]}sitemap.xml`;
        expect([...read(file).matchAll(/<loc>([^<]+)/g)].map((m) => m[1])).toEqual(pages.filter((p) => p.lang === lang).map((p) => ORIGIN + p.path));
        expect(read("/robots.txt")).toContain(`Sitemap: ${ORIGIN}${file}\n`);
    }
});

test("no em dashes, and nothing left untranslated", () => {
    for (const lang of LANGS) expect(JSON.stringify([COPY[lang], GUIDES[lang]])).not.toMatch(/[—–]/);
    expect(COPY.en.help.items.length).toBe(COPY.id.help.items.length);
});
