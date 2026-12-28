// Every page as HTML.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { COPY, SHELL } from "./copy";
import {
    AZVYA, COMMANDS, escape, KOFI, type Kind, LANGS, type Lang, ORIGIN, other, PACKAGES, PAGES, type PageKey, PATHS, REMOVE, REPO, rich, shareImage, VERSION,
} from "./site";

export type Asset = (name: string) => string;

/** The app's own icon, its plate left out so it takes the colours around it. */
export const MARK = `<svg class="mark" viewBox="0 0 128 128" aria-hidden="true"><rect x="8" y="8" width="112" height="112" rx="28" class="plate"/><g fill="none" class="sign" stroke-width="12" stroke-linecap="round" stroke-linejoin="round"><path d="M57.5 41.2A26 26 0 1 0 86.8 70.5"/><path d="M62 66 90 38"/><path d="M71.5 37H91v19.5"/></g></svg>`;
const GITHUB = `<svg viewBox="0 0 24 24" aria-hidden="true"><path fill="currentColor" d="M12 .297c-6.63 0-12 5.373-12 12 0 5.303 3.438 9.8 8.205 11.385.6.113.82-.258.82-.577 0-.285-.01-1.04-.015-2.04-3.338.724-4.042-1.61-4.042-1.61C4.422 18.07 3.633 17.7 3.633 17.7c-1.087-.744.084-.729.084-.729 1.205.084 1.838 1.236 1.838 1.236 1.07 1.835 2.809 1.305 3.495.998.108-.776.417-1.305.76-1.605-2.665-.3-5.466-1.332-5.466-5.93 0-1.31.465-2.38 1.235-3.22-.135-.303-.54-1.523.105-3.176 0 0 1.005-.322 3.3 1.23.96-.267 1.98-.399 3-.405 1.02.006 2.04.138 3 .405 2.28-1.552 3.285-1.23 3.285-1.23.645 1.653.24 2.873.12 3.176.765.84 1.23 1.91 1.23 3.22 0 4.61-2.805 5.625-5.475 5.92.42.36.81 1.096.81 2.22 0 1.606-.015 2.896-.015 3.286 0 .315.21.69.825.57C20.565 22.092 24 17.592 24 12.297c0-6.627-5.373-12-12-12"/></svg>`;
/** The photo that is sent in the demo: a bay at dusk. */
const PHOTO = `<svg viewBox="0 0 160 200" preserveAspectRatio="xMidYMid slice" aria-hidden="true"><path fill="#ffb37a" d="M0 0h160v200H0z"/><path fill="#ff8f6b" d="M0 62h160v70H0z"/><circle cx="108" cy="84" r="24" fill="#fff1cf"/><path fill="#7a3f63" d="m0 118 36-34 30 26 26-20 68 44v20H0z"/><path fill="#1f6f78" d="M0 134h160v66H0z"/><path d="M88 146h40M80 158h56M92 170h32" stroke="#ffd9a0" stroke-width="4" stroke-linecap="round"/><path fill="#12343d" d="M22 166h50l-8 14H32zM45 128v34H28z"/><path fill="#fff1cf" d="M49 124v38h22z"/></svg>`;

const KINDS = Object.keys(PACKAGES) as Kind[];
const code = (text: string, lang: Lang) =>
    `<div class="code"><pre tabindex="0"><code>${escape(text)}</code></pre><button type="button" data-copy="${escape(text)}" data-done="${COPY[lang].copied}">${COPY[lang].copy}</button></div>`;

function head(lang: Lang, key: PageKey | "lost", asset: Asset, data?: object[]): string {
    const { title, description } = COPY[lang].pages[key];
    const search =
        key === "lost"
            ? '<meta name="robots" content="noindex">'
            : `<link rel="canonical" href="${ORIGIN}${PATHS[key][lang]}">
${[...LANGS.map((l) => [l, PATHS[key][l]]), ["x-default", PATHS[key].en]].map(([l, to]) => `<link rel="alternate" hreflang="${l}" href="${ORIGIN}${to}">`).join("\n")}
<meta property="og:type" content="website">
<meta property="og:site_name" content="GoShare">
<meta property="og:locale" content="${lang === "id" ? "id_ID" : "en_US"}">
<meta property="og:title" content="${escape(title)}">
<meta property="og:description" content="${escape(description)}">
<meta property="og:url" content="${ORIGIN}${PATHS[key][lang]}">
<meta property="og:image" content="${ORIGIN}${shareImage(key, lang)}">
<meta property="og:image:width" content="1200">
<meta property="og:image:height" content="630">
<meta property="og:image:alt" content="${escape(title)}">
<meta name="twitter:card" content="summary_large_image">`;
    const facts = data
        ? `\n<script type="application/ld+json">${JSON.stringify({ "@context": "https://schema.org", "@graph": data }).replaceAll("<", "\\u003c")}</script>`
        : "";
    return `<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${escape(title)}</title>
<meta name="description" content="${escape(description)}">
<meta name="theme-color" content="#4fd1b5">
${search}
<link rel="icon" type="image/svg+xml" href="${asset("icon.svg")}">
<link rel="preload" href="${asset("rubik.woff2")}" as="font" type="font/woff2" crossorigin>
<link rel="stylesheet" href="${asset("styles.css")}">
<script type="module" src="${asset("main.js")}"></script>${facts}
</head>`;
}

function shell(lang: Lang, key: PageKey | "lost", asset: Asset, main: string, data?: object[]): string {
    const t = COPY[lang];
    const there = PATHS[key === "lost" ? "home" : key][other(lang)];
    const names = { id: "Bahasa Indonesia", en: "English" };
    const tongues = LANGS.map((l) =>
        l === lang
            ? `<span aria-current="true" title="${names[l]}">${l.toUpperCase()}</span>`
            : `<a href="${there}" hreflang="${l}" lang="${l}" title="${names[l]}" aria-label="${names[l]}">${l.toUpperCase()}</a>`,
    ).join("");
    const links = PAGES.filter((k) => k !== "home")
        .map((k) => `<a href="${PATHS[k][lang]}"${k === key ? ' aria-current="page"' : ""}>${t.nav[k]}</a>`)
        .join("");
    return `<!doctype html>
<html lang="${lang}">
${head(lang, key, asset, data)}
<body class="${key}">
<a class="skip" href="#main">${t.skip}</a>
<header class="top wrap">
<a class="brand" href="${PATHS.home[lang]}">${MARK}GoShare</a>
<nav aria-label="${t.menu}">${links}</nav>
<div class="tongue" role="group" aria-label="${t.language}">${tongues}</div>
<a class="icon" href="${REPO}" aria-label="GitHub">${GITHUB}</a>
</header>
<main id="main">
${main}
</main>
<footer class="end"><div class="wrap">
<div><a class="brand" href="${PATHS.home[lang]}">${MARK}GoShare</a><p>${escape(t.foot.line)}</p></div>
<ul>${[
        [t.nav.install, PATHS.install[lang]],
        [t.nav.help, PATHS.help[lang]],
        ["GitHub", REPO],
        [t.foot.report, `${REPO}/issues/new`],
        [t.foot.changes, `${REPO}/blob/main/CHANGELOG.md`],
        [t.foot.license, `${REPO}/blob/main/LICENSE`],
        ["Ko-fi", KOFI],
        [t.foot.by, AZVYA[lang]],
    ]
        .map(([name, to]) => `<li><a href="${to}">${escape(name)}</a></li>`)
        .join("")}</ul>
<p class="small">${escape(t.foot.mark)}</p>
</div></footer>
</body>
</html>
`;
}

const icon = {
    file: '<svg class="ic" viewBox="0 0 24 24" aria-hidden="true"><path d="M6 3h8l4 4v14H6z"/></svg>',
    screen: '<svg class="ic" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 5h16v11H4zM8 20h8"/></svg>',
    up: '<svg class="ic" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 17V8m-4 4 4-4 4 4M5 20h14"/></svg>',
};

/** A phone and the GoShare window. The photo can be thrown from one to the other; main.js does the rest. */
function demo(lang: Lang): string {
    const t = COPY[lang].demo;
    return `<div class="stage" role="group" aria-label="${escape(t.label)}" data-asks="${escape(t.asks)}" data-waiting="${escape(t.waiting)}" data-sending="${escape(t.sending)}" data-sent="${escape(t.sent)}" data-declined="${escape(t.declined)}">
<div class="window" lang="en">
<div class="bar"><b>GoShare</b><i></i><i></i><i></i></div>
<div class="card line">${icon.screen}<span><b>Aurelia</b><small>Phones nearby can find this computer</small></span></div>
<div class="card drop">${icon.up}<span>Drop files here to send them</span></div>
<p class="label">Transfers</p>
<div class="card list">
<div class="row ask" hidden>${icon.file}<span><b>IMG_2051.jpg</b><small>From Iris · 4.2 MB<br>PIN 9251</small><i class="track"><i></i></i></span><button type="button" class="no">Decline</button><button type="button" class="yes">Accept</button></div>
<div class="row old">${icon.file}<span><b>Laporan Desember.pdf</b><small>Received from Iris</small></span></div>
</div>
</div>
<div class="phone"><div class="face"><small class="who">Iris</small><div class="slot"></div><p class="say">${escape(t.hint)}</p></div></div>
<button type="button" class="shot" aria-label="${escape(t.throw)}">${PHOTO}</button>
<p class="hide" role="status"></p>
</div>`;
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
    author: { "@type": "Person", name: "Azvya Erstevan", url: AZVYA.en },
});

function home(lang: Lang, asset: Asset): string {
    const t = COPY[lang];
    const way = (part: Copyish, image: string, flip: boolean) => `<section class="way wrap${flip ? " flip" : ""}">
<div><h2>${escape(part.title)}</h2><ol>${part.steps.map((s) => `<li>${rich(s)}</li>`).join("")}</ol></div>
<figure><img src="${asset(image)}" alt="${escape(part.alt)}" width="1040" height="1447" loading="lazy" decoding="async"></figure>
</section>`;
    return `<section class="hero wrap">
<div class="pitch"><h1>${escape(t.h1)}</h1><p class="lead">${escape(t.lead)}</p>
<p class="go"><a class="btn" href="${PATHS.install[lang]}">${escape(t.download)}</a><a class="btn line" href="${REPO}">${escape(t.source)}</a></p>
<p class="small">${escape(t.facts)}</p></div>
${demo(lang)}
</section>
<div class="pale">
${way(t.receive, "receive.webp", false)}
${way(t.send, "send.webp", true)}
</div>
<section class="deep"><div class="wrap">
<h2>${escape(t.carry.title)}</h2>
<dl>${t.carry.items.map(([name, text]) => `<div><dt>${escape(name)}</dt><dd>${escape(text)}</dd></div>`).join("")}</dl>
<div class="shell"><div><h2>${escape(t.shell.title)}</h2><p>${rich(t.shell.body)}</p></div>${code(SHELL[lang], lang)}</div>
</div></section>
<section class="get wrap"><div><h2>${escape(t.get.title)}</h2><p class="lead">${escape(t.get.body)}</p><p><a href="${PATHS.install[lang]}">${escape(t.get.all)}</a></p></div>
<ul>${KINDS.map((k) => `<li><a href="${PACKAGES[k]}"><b>${escape(t.install.systems[k])}</b><span>${escape(t.install.button[k])}</span></a></li>`).join("")}</ul></section>
<section class="pale"><div class="faq wrap"><h2>${escape(t.faq.title)}</h2>
<div>${t.faq.items.map(([q, a]) => `<details><summary>${escape(q)}</summary><p>${escape(a)}</p></details>`).join("")}</div></div></section>`;
}
type Copyish = { title: string; steps: string[]; alt: string };

function install(lang: Lang): string {
    const t = COPY[lang].install;
    return `<section class="intro wrap"><h1>${escape(t.title)}</h1><p class="lead">${escape(t.lead)}</p></section>
<div class="pale"><section class="wrap packs">${KINDS.map(
        (k) => `<article id="${k}"><h2>${escape(t.systems[k])}</h2><a class="btn" href="${PACKAGES[k]}">${escape(t.button[k])}</a><p class="small">${escape(t.then)}</p>${code(COMMANDS[k], lang)}</article>`,
    ).join("")}</section>
<section class="wrap pairs">
<div><h2>${escape(t.afterTitle)}</h2><ol>${t.after.map((s) => `<li>${rich(s)}</li>`).join("")}</ol></div>
<div><h2>${escape(t.needsTitle)}</h2><ul>${t.needs.map((s) => `<li>${rich(s)}</li>`).join("")}</ul></div>
<div><h2>${escape(t.checkTitle)}</h2><p>${rich(t.check)}</p>${code("gh attestation verify goshare* --repo azvyae/goshare", lang)}</div>
<div><h2>${escape(t.removeTitle)}</h2>${KINDS.map((k) => `<p class="small">${escape(t.systems[k])}</p>${code(REMOVE[k], lang)}`).join("")}<p>${rich(t.remove)}</p></div>
<div><h2>${escape(t.sourceTitle)}</h2><p>${rich(t.build)}</p>${code(`git clone ${REPO}\ncd goshare\n./build.sh\n./install.sh`, lang)}</div>
</section></div>`;
}

function help(lang: Lang): string {
    const t = COPY[lang].help;
    return `<section class="intro wrap"><h1>${escape(t.title)}</h1><p class="lead">${escape(t.lead)}</p></section>
<div class="pale"><section class="wrap checks"><ol>${t.items
        .map((item) => `<li><h2>${escape(item.title)}</h2><div>${item.body.map((p) => `<p>${rich(p)}</p>`).join("")}${item.code ? code(item.code, lang) : ""}</div></li>`)
        .join("")}</ol>
<p class="lead">${escape(t.still)}</p><p><a class="btn" href="${REPO}/issues/new">${escape(t.report)}</a></p></section></div>`;
}

export function page(key: PageKey | "lost", lang: Lang, asset: Asset): string {
    const t = COPY[lang];
    if (key === "home") return shell(lang, key, asset, home(lang, asset), [app(lang)]);
    if (key === "install") return shell(lang, key, asset, install(lang), [app(lang)]);
    if (key === "help") return shell(lang, key, asset, help(lang));
    return shell(
        lang,
        key,
        asset,
        `<section class="intro wrap"><h1>${escape(t.lost.title)}</h1><p class="lead">${escape(t.lost.body)}</p><p class="go"><a class="btn" href="${PATHS.home[lang]}">${escape(t.lost.home)}</a></p></section>`,
    );
}
export const appIcon = () => readFileSync(join(import.meta.dir, "../../packaging/icons/dev.azvya.GoShare.svg"));
