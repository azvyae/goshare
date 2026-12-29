// Every page as HTML.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { COPY, SHELL } from "./copy";
import { article, GUIDES, type Guide } from "./guides";
import {
    AZVYA, COMMANDS, day, escape, KOFI, type Kind, LANGS, type Lang, ORIGIN, other, PACKAGES, PAGES, type PageKey, PATHS, REMOVE, REPO, rich, shareImage, UPDATED, VERSION,
} from "./site";

export type Asset = (name: string) => string;

/** The app's own icon, its plate left out so it takes the colours around it. */
export const MARK = `<svg class="mark" viewBox="0 0 128 128" aria-hidden="true"><rect x="8" y="8" width="112" height="112" rx="28" class="plate"/><g fill="none" class="sign" stroke-width="12" stroke-linecap="round" stroke-linejoin="round"><path d="M57.5 41.2A26 26 0 1 0 86.8 70.5"/><path d="M62 66 90 38"/><path d="M71.5 37H91v19.5"/></g></svg>`;
const GITHUB = `<svg viewBox="0 0 24 24" aria-hidden="true"><path fill="currentColor" d="M12 .297c-6.63 0-12 5.373-12 12 0 5.303 3.438 9.8 8.205 11.385.6.113.82-.258.82-.577 0-.285-.01-1.04-.015-2.04-3.338.724-4.042-1.61-4.042-1.61C4.422 18.07 3.633 17.7 3.633 17.7c-1.087-.744.084-.729.084-.729 1.205.084 1.838 1.236 1.838 1.236 1.07 1.835 2.809 1.305 3.495.998.108-.776.417-1.305.76-1.605-2.665-.3-5.466-1.332-5.466-5.93 0-1.31.465-2.38 1.235-3.22-.135-.303-.54-1.523.105-3.176 0 0 1.005-.322 3.3 1.23.96-.267 1.98-.399 3-.405 1.02.006 2.04.138 3 .405 2.28-1.552 3.285-1.23 3.285-1.23.645 1.653.24 2.873.12 3.176.765.84 1.23 1.91 1.23 3.22 0 4.61-2.805 5.625-5.475 5.92.42.36.81 1.096.81 2.22 0 1.606-.015 2.896-.015 3.286 0 .315.21.69.825.57C20.565 22.092 24 17.592 24 12.297c0-6.627-5.373-12-12-12"/></svg>`;
/** The photo that is sent in the demo: a bay at dusk. */
const PHOTO = `<svg viewBox="0 0 160 200" preserveAspectRatio="xMidYMid slice" aria-hidden="true"><path fill="#ffb37a" d="M0 0h160v200H0z"/><path fill="#ff8f6b" d="M0 62h160v70H0z"/><circle cx="108" cy="84" r="24" fill="#fff1cf"/><path fill="#7a3f63" d="m0 118 36-34 30 26 26-20 68 44v20H0z"/><path fill="#1f6f78" d="M0 134h160v66H0z"/><path d="M88 146h40M80 158h56M92 170h32" stroke="#ffd9a0" stroke-width="4" stroke-linecap="round"/><path fill="#12343d" d="M22 166h50l-8 14H32zM45 128v34H28z"/><path fill="#fff1cf" d="M49 124v38h22z"/></svg>`;
const COFFEE = `<svg viewBox="0 0 24 24" aria-hidden="true"><path fill="currentColor" d="M11.351 2.715c-2.7 0-4.986.025-6.83.26C2.078 3.285 0 5.154 0 8.61c0 3.506.182 6.13 1.585 8.493 1.584 2.701 4.233 4.182 7.662 4.182h.83c4.209 0 6.494-2.234 7.637-4a9.5 9.5 0 0 0 1.091-2.338C21.792 14.688 24 12.22 24 9.208v-.415c0-3.247-2.13-5.507-5.792-5.87-1.558-.156-2.65-.208-6.857-.208m0 1.947c4.208 0 5.09.052 6.571.182 2.624.311 4.13 1.584 4.13 4v.39c0 2.156-1.792 3.844-3.87 3.844h-.935l-.156.649c-.208 1.013-.597 1.818-1.039 2.546-.909 1.428-2.545 3.064-5.922 3.064h-.805c-2.571 0-4.831-.883-6.078-3.195-1.09-2-1.298-4.155-1.298-7.506 0-2.181.857-3.402 3.012-3.714 1.533-.233 3.559-.26 6.39-.26m6.547 2.287c-.416 0-.65.234-.65.546v2.935c0 .311.234.545.65.545 1.324 0 2.051-.754 2.051-2s-.727-2.026-2.052-2.026m-10.39.182c-1.818 0-3.013 1.48-3.013 3.142 0 1.533.858 2.857 1.949 3.897.727.701 1.87 1.429 2.649 1.896a1.47 1.47 0 0 0 1.507 0c.78-.467 1.922-1.195 2.623-1.896 1.117-1.039 1.974-2.364 1.974-3.897 0-1.662-1.247-3.142-3.039-3.142-1.065 0-1.792.545-2.338 1.298-.493-.753-1.246-1.298-2.312-1.298"/></svg>`;

const KINDS = Object.keys(PACKAGES) as Kind[];
const NAMES = { id: "Bahasa Indonesia", en: "English" };
const PERSON = { "@type": "Person", name: "Azvya Erstevan", url: AZVYA.en };
const code = (text: string, lang: Lang) =>
    `<div class="code"><pre tabindex="0"><code>${escape(text)}</code></pre><button type="button" data-copy="${escape(text)}" data-done="${COPY[lang].copied}">${COPY[lang].copy}</button></div>`;

interface Page {
    lang: Lang;
    kind: PageKey | "guide" | "lost";
    title: string;
    description: string;
    /** Nothing for a page that stays out of search. */
    path?: string;
    /** The same page in the other language. */
    twin?: string;
    data?: object[];
    main: string;
}

function head({ lang, kind, title, description, path, twin, data }: Page, asset: Asset): string {
    const twins: [string, string][] = path && twin ? LANGS.map((l) => [l, l === lang ? path : twin]) : [];
    // Whoever speaks neither language is better served in English.
    if (path && twin) twins.push(["x-default", lang === "en" ? path : twin]);
    const search = path
        ? `<link rel="canonical" href="${ORIGIN}${path}">
${twins.map(([l, to]) => `<link rel="alternate" hreflang="${l}" href="${ORIGIN}${to}">\n`).join("")}<meta property="og:type" content="${kind === "guide" ? "article" : "website"}">
<meta property="og:site_name" content="GoShare">
<meta property="og:locale" content="${lang === "id" ? "id_ID" : "en_US"}">
<meta property="og:title" content="${escape(title)}">
<meta property="og:description" content="${escape(description)}">
<meta property="og:url" content="${ORIGIN}${path}">
<meta property="og:image" content="${ORIGIN}${shareImage(path)}">
<meta property="og:image:width" content="1200">
<meta property="og:image:height" content="630">
<meta property="og:image:alt" content="${escape(title)}">
<meta name="twitter:card" content="summary_large_image">`
        : '<meta name="robots" content="noindex">';
    const facts = data
        ? `\n<script type="application/ld+json">${JSON.stringify({ "@context": "https://schema.org", "@graph": data }).replaceAll("<", "\\u003c")}</script>`
        : "";
    return `<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${escape(title)}</title>
<meta name="description" content="${escape(description)}">
<meta name="theme-color" content="#ffb787">
${search}
<link rel="icon" type="image/svg+xml" href="${asset("icon.svg")}">
<link rel="preload" href="${asset("funnel-display.woff2")}" as="font" type="font/woff2" crossorigin>
<link rel="preload" href="${asset("funnel-sans.woff2")}" as="font" type="font/woff2" crossorigin>
<link rel="stylesheet" href="${asset("styles.css")}">
<script type="module" src="${asset("main.js")}"></script>${facts}
</head>`;
}

function document(page: Page, asset: Asset): string {
    const { lang, kind, path, main } = page;
    const t = COPY[lang];
    const there = page.twin ?? (kind === "guide" ? PATHS.guides : PATHS.home)[other(lang)];
    const tongues = LANGS.map((l) =>
        l === lang
            ? `<span aria-current="true" title="${NAMES[l]}">${l.toUpperCase()}</span>`
            : `<a href="${there}" hreflang="${l}" lang="${l}" title="${NAMES[l]}" aria-label="${NAMES[l]}">${l.toUpperCase()}</a>`,
    ).join("");
    const links = PAGES.filter((k) => k !== "home")
        .map((k) => `<a href="${PATHS[k][lang]}"${PATHS[k][lang] === path ? ' aria-current="page"' : ""}>${t.nav[k]}</a>`)
        .join("");
    const list = (items: [string, string][]) => `<ul>${items.map(([name, to]) => `<li><a href="${to}">${escape(name)}</a></li>`).join("")}</ul>`;
    return `<!doctype html>
<html lang="${lang}">
${head(page, asset)}
<body class="${kind}">
<a class="skip" href="#main">${t.skip}</a>
<header class="top">
<div><a class="brand" href="${PATHS.home[lang]}">${MARK}GoShare</a><nav aria-label="${t.menu}">${links}</nav></div>
<div><div class="tongue" role="group" aria-label="${t.language}">${tongues}</div>
<a class="icon" href="${REPO}" aria-label="GitHub">${GITHUB}</a>
<a class="kofi" href="${KOFI}">${COFFEE}<span>Ko-fi</span></a>
<details class="small-menu"><summary>${t.menu}</summary><nav aria-label="${t.menu}">${links}<a href="${REPO}">GitHub</a></nav></details></div>
</header>
<main id="main">
${main}
</main>
<footer class="end"><div class="wrap">
<div><a class="brand" href="${PATHS.home[lang]}">${MARK}GoShare</a><p>${escape(t.foot.line)}</p><a class="btn" href="${KOFI}">${COFFEE}${escape(t.kofi)}</a></div>
<div><h2>${t.nav.guides}</h2>${list(GUIDES[lang].map((g) => [g.label, g.path]))}</div>
<div><h2>GoShare</h2>${list([
        [t.nav.install, PATHS.install[lang]],
        [t.nav.help, PATHS.help[lang]],
        ["GitHub", REPO],
        [t.foot.report, `${REPO}/issues/new`],
        [t.foot.changes, `${REPO}/blob/main/CHANGELOG.md`],
        [t.foot.license, `${REPO}/blob/main/LICENSE`],
        [t.foot.by, AZVYA[lang]],
        [NAMES[other(lang)], there],
    ])}</div>
<p class="small">${escape(t.foot.mark)}</p>
</div></footer>
</body>
</html>
`;
}

const icon = {
    file: '<svg class="ic" viewBox="0 0 24 24" aria-hidden="true"><path d="M6 3h8l4 4v14H6z"/></svg>',
    screen: '<svg class="ic" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 5h16v11H4zM8 20h8"/></svg>',
};
/** The phone's colour, drawn as one shape so its edge can be pulled; main.js draws it. */
const SKIN = '<svg class="skin" aria-hidden="true"><path/></svg>';

/** Phone on the left, Linux on the right. The photo can be thrown across; main.js does the rest. */
function hero(lang: Lang): string {
    const t = COPY[lang];
    const d = t.demo;
    return `<section class="hero split" data-asks="${escape(d.asks)}" data-waiting="${escape(d.waiting)}" data-sending="${escape(d.sending)}" data-sent="${escape(d.sent)}" data-declined="${escape(d.declined)}">
${SKIN}
<h1><span>${escape(t.h1[0])}</span> <span>${escape(t.h1[1])}</span></h1>
<div class="pitch"><p class="lead">${escape(t.lead)}</p>
<p class="go"><a class="btn" href="${PATHS.install[lang]}">${escape(t.download)}</a><a class="btn line" href="${REPO}">${escape(t.source)}</a></p></div>
<div class="window" lang="en">
<div class="bar"><b>GoShare</b><i></i><i></i><i></i></div>
<div class="card line">${icon.screen}<span><b>Laptop</b><small>Phones nearby can find this computer</small></span></div>
<p class="label">Transfers</p>
<div class="card list">
<div class="row ask" hidden>${icon.file}<span><b>IMG_2051.jpg</b><small>From Phone · 4.2 MB<br>PIN 9251</small><i class="track"><i></i></i></span><button type="button" class="no">Decline</button><button type="button" class="yes">Accept</button></div>
<div class="row old">${icon.file}<span><b>Laporan Desember.pdf</b><small>Received from Phone</small></span></div>
</div></div>
<div class="phone"><div class="face"><small class="who">Phone</small><div class="slot"><button type="button" class="shot" aria-label="${escape(d.throw)}">${PHOTO}</button></div><p class="say">${escape(d.hint)}</p></div></div>
<p class="hide" role="status"></p>
</section>`;
}

const app = (lang: Lang) => ({
    "@type": "SoftwareApplication",
    name: "GoShare",
    description: COPY[lang].pages.home.description,
    applicationCategory: "UtilitiesApplication",
    operatingSystem: "Linux",
    softwareVersion: VERSION,
    url: `${ORIGIN}${PATHS.home[lang]}`,
    downloadUrl: `${ORIGIN}${PATHS.install[lang]}`,
    license: `${REPO}/blob/main/LICENSE`,
    offers: { "@type": "Offer", price: 0, priceCurrency: "USD" },
    author: PERSON,
});

const packages = (lang: Lang) => {
    const t = COPY[lang];
    return `<section class="get"><div class="wrap"><div><h2>${escape(t.get.title)}</h2><p>${escape(t.facts)}</p><p><a href="${PATHS.install[lang]}">${escape(t.get.all)}</a></p></div>
<ul>${KINDS.map((k) => `<li><a href="${PACKAGES[k]}"><b>${escape(t.install.systems[k])}</b><span>${escape(t.install.button[k])}</span></a></li>`).join("")}</ul></div></section>`;
};
/** Heading on the phone's side, its answer on the other. */
const intro = (h1: string, short: string, extra = "") =>
    `<section class="intro split"><h1>${escape(h1)}</h1><div><p class="lead">${escape(short)}</p>${extra}</div></section>`;
const index = (guides: Guide[], level: 2 | 3) =>
    `<ul class="index">${guides.map((g) => `<li><a href="${g.path}"><h${level}>${escape(g.label)}</h${level}><p>${escape(g.short)}</p></a></li>`).join("")}</ul>`;

function home(lang: Lang, asset: Asset): string {
    const t = COPY[lang];
    const way = (part: { title: string; steps: string[]; alt: string }, image: string) =>
        `<div class="way"><h2>${escape(part.title)}</h2><ol>${part.steps.map((s) => `<li>${rich(s)}</li>`).join("")}</ol>
<figure><img src="${asset(image)}" alt="${escape(part.alt)}" width="1040" height="1447" loading="lazy" decoding="async"></figure></div>`;
    return `${hero(lang)}
<section class="ways split">
${SKIN}
<div class="lane" aria-hidden="true"><i class="fly photo">${PHOTO}</i><i class="fly paper"><svg viewBox="0 0 80 100"><path fill="#fff" d="M4 0h50l22 22v78H4z"/><path fill="#cfe9e1" d="M54 0v22h22z"/><path d="M18 40h40M18 54h40M18 68h24" stroke="#0f7663" stroke-width="5" stroke-linecap="round"/></svg></i></div>
${way(t.receive, "receive.webp")}
${way(t.send, "send.webp")}
</section>
<section class="carry wrap"><h2>${escape(t.carry.title)}</h2>
<dl>${t.carry.items.map(([name, text]) => `<div><dt>${escape(name)}</dt><dd>${escape(text)}</dd></div>`).join("")}</dl>
<div class="shell"><div><h2>${escape(t.shell.title)}</h2><p>${rich(t.shell.body)}</p></div>${code(SHELL[lang], lang)}</div></section>
${packages(lang)}
<section class="more wrap"><h2>${escape(t.guides.title)}</h2><p class="lead">${escape(t.guides.lead)}</p>${index(GUIDES[lang], 3)}</section>
<section class="faq wrap"><h2>${escape(t.faq.title)}</h2>
<div>${t.faq.items.map(([q, a]) => `<details><summary>${escape(q)}</summary><p>${escape(a)}</p></details>`).join("")}</div></section>`;
}

function install(lang: Lang): string {
    const t = COPY[lang].install;
    return `${intro(t.title, t.lead)}
<section class="wrap packs">${KINDS.map(
        (k) => `<article id="${k}"><h2>${escape(t.systems[k])}</h2><a class="btn" href="${PACKAGES[k]}">${escape(t.button[k])}</a><p class="small">${escape(t.then)}</p>${code(COMMANDS[k], lang)}</article>`,
    ).join("")}</section>
<section class="wrap pairs">
<div><h2>${escape(t.afterTitle)}</h2><ol>${t.after.map((s) => `<li>${rich(s)}</li>`).join("")}</ol></div>
<div><h2>${escape(t.needsTitle)}</h2><ul>${t.needs.map((s) => `<li>${rich(s)}</li>`).join("")}</ul></div>
<div><h2>${escape(t.checkTitle)}</h2><p>${rich(t.check)}</p>${code("gh attestation verify goshare* --repo azvyae/goshare", lang)}</div>
<div><h2>${escape(t.removeTitle)}</h2>${KINDS.map((k) => `<p class="small">${escape(t.systems[k])}</p>${code(REMOVE[k], lang)}`).join("")}<p>${rich(t.remove)}</p></div>
<div><h2>${escape(t.sourceTitle)}</h2><p>${rich(t.build)}</p>${code(`git clone ${REPO}\ncd goshare\n./build.sh package\nsudo apt install ./dist/goshare_*_amd64.deb`, lang)}</div>
</section>`;
}

function help(lang: Lang): string {
    const t = COPY[lang].help;
    return `${intro(t.title, t.lead)}
<section class="wrap checks"><ol>${t.items
        .map((item) => `<li><h2>${escape(item.title)}</h2><div>${item.body.map((p) => `<p>${rich(p)}</p>`).join("")}${item.code ? code(item.code, lang) : ""}</div></li>`)
        .join("")}</ol>
<p class="lead">${escape(t.still)}</p><p><a class="btn" href="${REPO}/issues/new">${escape(t.report)}</a></p></section>`;
}

const trail = (lang: Lang, steps: [string, string][]) => ({
    "@type": "BreadcrumbList",
    itemListElement: steps.map(([name, path], i) => ({ "@type": "ListItem", position: i + 1, name, item: `${ORIGIN}${path}` })),
    inLanguage: lang,
});

export function corePage(key: PageKey, lang: Lang, asset: Asset): string {
    const t = COPY[lang];
    const main = {
        home: () => home(lang, asset),
        install: () => install(lang),
        guides: () => `${intro(t.guides.h1, t.guides.short)}<section class="more wrap">${index(GUIDES[lang], 2)}</section>${packages(lang)}`,
        help: () => help(lang),
    }[key]();
    const data = key === "home" || key === "install" ? [app(lang)] : key === "guides" ? [trail(lang, [["GoShare", PATHS.home[lang]], [t.nav.guides, PATHS.guides[lang]]])] : undefined;
    return document({ lang, kind: key, ...t.pages[key], path: PATHS[key][lang], twin: PATHS[key][other(lang)], data, main }, asset);
}

export function guidePage(guide: Guide, asset: Asset): string {
    const { lang } = guide;
    const t = COPY[lang];
    const { html, contents } = article(lang, guide.body);
    const next = guide.next.map((slug) => {
        const found = GUIDES[lang].find((g) => g.slug === slug);
        if (!found) throw new Error(`${guide.path} points to ${slug}, which does not exist`);
        return found;
    });
    const main = `${intro(guide.h1, guide.short, `<p class="small">${t.guides.updated} <time datetime="${guide.updated}">${day(lang, guide.updated)}</time></p>`)}
<div class="wrap reading">
<nav class="contents" aria-label="${escape(t.guides.contents)}"><h2>${escape(t.guides.contents)}</h2><ul>${contents.map((c) => `<li><a href="#${c.id}">${c.text}</a></li>`).join("")}</ul></nav>
<article>${html}</article>
</div>
<section class="more wrap"><h2>${escape(t.guides.next)}</h2>${index(next, 3)}</section>
${packages(lang)}`;
    const data = [
        {
            "@type": "TechArticle",
            headline: guide.h1,
            description: guide.description,
            inLanguage: lang,
            datePublished: UPDATED,
            dateModified: guide.updated,
            image: `${ORIGIN}${shareImage(guide.path)}`,
            mainEntityOfPage: `${ORIGIN}${guide.path}`,
            author: PERSON,
        },
        trail(lang, [["GoShare", PATHS.home[lang]], [t.nav.guides, PATHS.guides[lang]], [guide.label, guide.path]]),
    ];
    return document({ lang, kind: "guide", title: guide.title, description: guide.description, path: guide.path, twin: guide.pair, data, main }, asset);
}

export function lostPage(lang: Lang, asset: Asset): string {
    const t = COPY[lang];
    const extra = `<p class="go"><a class="btn" href="${PATHS.home[lang]}">${escape(t.lost.home)}</a></p>`;
    return document({ lang, kind: "lost", ...t.pages.lost, main: intro(t.lost.title, t.lost.body, extra) }, asset);
}
export const appIcon = () => readFileSync(join(import.meta.dir, "../../packaging/icons/dev.azvya.GoShare.svg"));
