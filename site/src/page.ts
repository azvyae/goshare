// Every page as HTML.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { COPY, SHELL } from "./copy";
import { article, GUIDES, type Guide } from "./guides";
import {
    AZVYA, COMMANDS, day, escape, FILES, KOFI, type Kind, LANGS, type Lang, ORIGIN, other, PACKAGES, PAGES, type PageKey, PATHS, REMOVE, REPO, rich, shareImage, UPDATED, VERSION,
} from "./site";

export type Asset = (name: string) => string;

/** The app's own icon, its plate left out so it takes the colours around it. */
export const MARK = `<svg class="mark" viewBox="0 0 128 128" aria-hidden="true"><rect x="8" y="8" width="112" height="112" rx="28" class="plate"/><g fill="none" class="sign" stroke-width="12" stroke-linecap="round" stroke-linejoin="round"><path d="M57.5 41.2A26 26 0 1 0 86.8 70.5"/><path d="M62 66 90 38"/><path d="M71.5 37H91v19.5"/></g></svg>`;
const GITHUB = `<svg viewBox="0 0 24 24" aria-hidden="true"><path fill="currentColor" d="M12 .297c-6.63 0-12 5.373-12 12 0 5.303 3.438 9.8 8.205 11.385.6.113.82-.258.82-.577 0-.285-.01-1.04-.015-2.04-3.338.724-4.042-1.61-4.042-1.61C4.422 18.07 3.633 17.7 3.633 17.7c-1.087-.744.084-.729.084-.729 1.205.084 1.838 1.236 1.838 1.236 1.07 1.835 2.809 1.305 3.495.998.108-.776.417-1.305.76-1.605-2.665-.3-5.466-1.332-5.466-5.93 0-1.31.465-2.38 1.235-3.22-.135-.303-.54-1.523.105-3.176 0 0 1.005-.322 3.3 1.23.96-.267 1.98-.399 3-.405 1.02.006 2.04.138 3 .405 2.28-1.552 3.285-1.23 3.285-1.23.645 1.653.24 2.873.12 3.176.765.84 1.23 1.91 1.23 3.22 0 4.61-2.805 5.625-5.475 5.92.42.36.81 1.096.81 2.22 0 1.606-.015 2.896-.015 3.286 0 .315.21.69.825.57C20.565 22.092 24 17.592 24 12.297c0-6.627-5.373-12-12-12"/></svg>`;
/** The photo that is sent in the demo: a bay at dusk. */
const PHOTO = `<svg viewBox="0 0 160 200" preserveAspectRatio="xMidYMid slice" aria-hidden="true"><path fill="#ffb37a" d="M0 0h160v200H0z"/><path fill="#ff8f6b" d="M0 62h160v70H0z"/><circle cx="108" cy="84" r="24" fill="#fff1cf"/><path fill="#7a3f63" d="m0 118 36-34 30 26 26-20 68 44v20H0z"/><path fill="#1f6f78" d="M0 134h160v66H0z"/><path d="M88 146h40M80 158h56M92 170h32" stroke="#ffd9a0" stroke-width="4" stroke-linecap="round"/><path fill="#12343d" d="M22 166h50l-8 14H32zM45 128v34H28z"/><path fill="#fff1cf" d="M49 124v38h22z"/></svg>`;
/** Tux, from Simple Icons. */
const TUX = `<svg class="tux" viewBox="0 0 24 24" aria-hidden="true"><path fill="currentColor" d="M12.504 0c-.155 0-.315.008-.48.021-4.226.333-3.105 4.807-3.17 6.298-.076 1.092-.3 1.953-1.05 3.02-.885 1.051-2.127 2.75-2.716 4.521-.278.832-.41 1.684-.287 2.489a.424.424 0 00-.11.135c-.26.268-.45.6-.663.839-.199.199-.485.267-.797.4-.313.136-.658.269-.864.68-.09.189-.136.394-.132.602 0 .199.027.4.055.536.058.399.116.728.04.97-.249.68-.28 1.145-.106 1.484.174.334.535.47.94.601.81.2 1.91.135 2.774.6.926.466 1.866.67 2.616.47.526-.116.97-.464 1.208-.946.587-.003 1.23-.269 2.26-.334.699-.058 1.574.267 2.577.2.025.134.063.198.114.333l.003.003c.391.778 1.113 1.132 1.884 1.071.771-.06 1.592-.536 2.257-1.306.631-.765 1.683-1.084 2.378-1.503.348-.199.629-.469.649-.853.023-.4-.2-.811-.714-1.376v-.097l-.003-.003c-.17-.2-.25-.535-.338-.926-.085-.401-.182-.786-.492-1.046h-.003c-.059-.054-.123-.067-.188-.135a.357.357 0 00-.19-.064c.431-1.278.264-2.55-.173-3.694-.533-1.41-1.465-2.638-2.175-3.483-.796-1.005-1.576-1.957-1.56-3.368.026-2.152.236-6.133-3.544-6.139zm.529 3.405h.013c.213 0 .396.062.584.198.19.135.33.332.438.533.105.259.158.459.166.724 0-.02.006-.04.006-.06v.105a.086.086 0 01-.004-.021l-.004-.024a1.807 1.807 0 01-.15.706.953.953 0 01-.213.335.71.71 0 00-.088-.042c-.104-.045-.198-.064-.284-.133a1.312 1.312 0 00-.22-.066c.05-.06.146-.133.183-.198.053-.128.082-.264.088-.402v-.02a1.21 1.21 0 00-.061-.4c-.045-.134-.101-.2-.183-.333-.084-.066-.167-.132-.267-.132h-.016c-.093 0-.176.03-.262.132a.8.8 0 00-.205.334 1.18 1.18 0 00-.09.4v.019c.002.089.008.179.02.267-.193-.067-.438-.135-.607-.202a1.635 1.635 0 01-.018-.2v-.02a1.772 1.772 0 01.15-.768c.082-.22.232-.406.43-.533a.985.985 0 01.594-.2zm-2.962.059h.036c.142 0 .27.048.399.135.146.129.264.288.344.465.09.199.14.4.153.667v.004c.007.134.006.2-.002.266v.08c-.03.007-.056.018-.083.024-.152.055-.274.135-.393.2.012-.09.013-.18.003-.267v-.015c-.012-.133-.04-.2-.082-.333a.613.613 0 00-.166-.267.248.248 0 00-.183-.064h-.021c-.071.006-.13.04-.186.132a.552.552 0 00-.12.27.944.944 0 00-.023.33v.015c.012.135.037.2.08.334.046.134.098.2.166.268.01.009.02.018.034.024-.07.057-.117.07-.176.136a.304.304 0 01-.131.068 2.62 2.62 0 01-.275-.402 1.772 1.772 0 01-.155-.667 1.759 1.759 0 01.08-.668 1.43 1.43 0 01.283-.535c.128-.133.26-.2.418-.2zm1.37 1.706c.332 0 .733.065 1.216.399.293.2.523.269 1.052.468h.003c.255.136.405.266.478.399v-.131a.571.571 0 01.016.47c-.123.31-.516.643-1.063.842v.002c-.268.135-.501.333-.775.465-.276.135-.588.292-1.012.267a1.139 1.139 0 01-.448-.067 3.566 3.566 0 01-.322-.198c-.195-.135-.363-.332-.612-.465v-.005h-.005c-.4-.246-.616-.512-.686-.71-.07-.268-.005-.47.193-.6.224-.135.38-.271.483-.336.104-.074.143-.102.176-.131h.002v-.003c.169-.202.436-.47.839-.601.139-.036.294-.065.466-.065zm2.8 2.142c.358 1.417 1.196 3.475 1.735 4.473.286.534.855 1.659 1.102 3.024.156-.005.33.018.513.064.646-1.671-.546-3.467-1.089-3.966-.22-.2-.232-.335-.123-.335.59.534 1.365 1.572 1.646 2.757.13.535.16 1.104.021 1.67.067.028.135.06.205.067 1.032.534 1.413.938 1.23 1.537v-.043c-.06-.003-.12 0-.18 0h-.016c.151-.467-.182-.825-1.065-1.224-.915-.4-1.646-.336-1.77.465-.008.043-.013.066-.018.135-.068.023-.139.053-.209.064-.43.268-.662.669-.793 1.187-.13.533-.17 1.156-.205 1.869v.003c-.02.334-.17.838-.319 1.35-1.5 1.072-3.58 1.538-5.348.334a2.645 2.645 0 00-.402-.533 1.45 1.45 0 00-.275-.333c.182 0 .338-.03.465-.067a.615.615 0 00.314-.334c.108-.267 0-.697-.345-1.163-.345-.467-.931-.995-1.788-1.521-.63-.4-.986-.87-1.15-1.396-.165-.534-.143-1.085-.015-1.645.245-1.07.873-2.11 1.274-2.763.107-.065.037.135-.408.974-.396.751-1.14 2.497-.122 3.854a8.123 8.123 0 01.647-2.876c.564-1.278 1.743-3.504 1.836-5.268.048.036.217.135.289.202.218.133.38.333.59.465.21.201.477.335.876.335.039.003.075.006.11.006.412 0 .73-.134.997-.268.29-.134.52-.334.74-.4h.005c.467-.135.835-.402 1.044-.7zm2.185 8.958c.037.6.343 1.245.882 1.377.588.134 1.434-.333 1.791-.765l.211-.01c.315-.007.577.01.847.268l.003.003c.208.199.305.53.391.876.085.4.154.78.409 1.066.486.527.645.906.636 1.14l.003-.007v.018l-.003-.012c-.015.262-.185.396-.498.595-.63.401-1.746.712-2.457 1.57-.618.737-1.37 1.14-2.036 1.191-.664.053-1.237-.2-1.574-.898l-.005-.003c-.21-.4-.12-1.025.056-1.69.176-.668.428-1.344.463-1.897.037-.714.076-1.335.195-1.814.12-.465.308-.797.641-.984l.045-.022zm-10.814.049h.01c.053 0 .105.005.157.014.376.055.706.333 1.023.752l.91 1.664.003.003c.243.533.754 1.064 1.189 1.637.434.598.77 1.131.729 1.57v.006c-.057.744-.48 1.148-1.125 1.294-.645.135-1.52.002-2.395-.464-.968-.536-2.118-.469-2.857-.602-.369-.066-.61-.2-.723-.4-.11-.2-.113-.602.123-1.23v-.004l.002-.003c.117-.334.03-.752-.027-1.118-.055-.401-.083-.71.043-.94.16-.334.396-.4.69-.533.294-.135.64-.202.915-.47h.002v-.002c.256-.268.445-.601.668-.838.19-.201.38-.336.663-.336zm7.159-9.074c-.435.201-.945.535-1.488.535-.542 0-.97-.267-1.28-.466-.154-.134-.28-.268-.373-.335-.164-.134-.144-.333-.074-.333.109.016.129.134.199.2.096.066.215.2.36.333.292.2.68.467 1.167.467.485 0 1.053-.267 1.398-.466.195-.135.445-.334.648-.467.156-.136.149-.267.279-.267.128.016.034.134-.147.332a8.097 8.097 0 01-.69.468zm-1.082-1.583V5.64c-.006-.02.013-.042.029-.05.074-.043.18-.027.26.004.063 0 .16.067.15.135-.006.049-.085.066-.135.066-.055 0-.092-.043-.141-.068-.052-.018-.146-.008-.163-.065zm-.551 0c-.02.058-.113.049-.166.066-.047.025-.086.068-.14.068-.05 0-.13-.02-.136-.068-.01-.066.088-.133.15-.133.08-.031.184-.047.259-.005.019.009.036.03.03.05v.02h.003z"/></svg>`;
/** Shown instead of the penguin once the button is for Windows. */
const PANES = '<svg class="panes" viewBox="0 0 24 24" aria-hidden="true"><path fill="currentColor" d="M2 2h9.5v9.5H2zM12.5 2H22v9.5h-9.5zM2 12.5h9.5V22H2zM12.5 12.5H22V22h-9.5z"/></svg>';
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
<div class="go">${pick(lang)}<a class="btn line" href="${REPO}">${escape(t.source)}</a></div></div>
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
    operatingSystem: "Linux, Windows 10, Windows 11",
    softwareVersion: VERSION,
    url: `${ORIGIN}${PATHS.home[lang]}`,
    downloadUrl: `${ORIGIN}${PATHS.install[lang]}`,
    license: `${REPO}/blob/main/LICENSE`,
    offers: { "@type": "Offer", price: 0, priceCurrency: "USD" },
    author: PERSON,
});

/**
 * One download button with the other systems behind its arrow. It starts out as a plain link to the install page;
 * main.js names the visitor's system on it. On the install page (`here`) the links are the packages themselves,
 * elsewhere they lead there, where the download starts and the command to run is.
 */
function pick(lang: Lang, here = false): string {
    const t = COPY[lang];
    const to = (k: Kind) => (here ? PACKAGES[k] : `${PATHS.install[lang]}#${k}`);
    const name = (k: Kind) => (k === "deb" ? "Ubuntu/Debian" : t.install.systems[k]); // short enough for a button
    const label = here ? `${t.pick.for} ${name("deb")}` : t.download;
    return `<div class="pick" data-for="${escape(t.pick.for)}"${here ? " data-here" : ""}><a class="btn" href="${here ? PACKAGES.deb : PATHS.install[lang]}">${TUX}${PANES}<span>${escape(label)}</span></a><button type="button" class="else" aria-expanded="false" aria-label="${escape(t.pick.others)}"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m6 9.5 6 6 6-6"/></svg></button>
<ul>${KINDS.map((k) => `<li><a href="${to(k)}" data-kind="${k}" data-name="${name(k)}"><b>${escape(t.install.systems[k])}</b><span>${FILES[k]}</span></a></li>`).join("")}</ul></div>`;
}

const packages = (lang: Lang) => {
    const t = COPY[lang];
    return `<section class="get"><div class="wrap"><div><h2>${escape(t.get.title)}</h2><p>${escape(t.facts)}</p></div>
<div>${pick(lang)}<p><a href="${PATHS.install[lang]}">${escape(t.get.all)}</a></p></div></div></section>`;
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
<section class="wrap packs"><div>${pick(lang, true)}<p class="small" role="status" data-text="${escape(COPY[lang].pick.started)}"></p></div>
<div>${KINDS.map(
        (k, i) => `<div class="run${i ? "" : " on"}" data-run="${k}"><h2>${escape(k === "windows" ? t.thenWindows : t.then)}</h2><p class="small">${escape(t.systems[k])}</p>${k === "windows" ? `<ol>${t.windows.map((s) => `<li>${rich(s)}</li>`).join("")}</ol>` : code(COMMANDS[k], lang)}</div>`,
    ).join("")}</div></section>
<section class="wrap pairs">
<div><h2>${escape(t.afterTitle)}</h2><ol>${t.after.map((s) => `<li>${rich(s)}</li>`).join("")}</ol></div>
<div><h2>${escape(t.needsTitle)}</h2><ul>${t.needs.map((s) => `<li>${rich(s)}</li>`).join("")}</ul></div>
<div><h2>${escape(t.checkTitle)}</h2><p>${rich(t.check)}</p>${code("gh attestation verify goshare* --repo azvyae/goshare", lang)}</div>
<div><h2>${escape(t.removeTitle)}</h2>${KINDS.map((k) => `<p class="small">${escape(t.systems[k])}</p>${k === "windows" ? `<p>${rich(t.removeWindows)}</p>` : code(REMOVE[k], lang)}`).join("")}<p>${rich(t.remove)}</p></div>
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
