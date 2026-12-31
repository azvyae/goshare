// Addresses, and which page lives where in each language.
import { readFileSync } from "node:fs";
import { join } from "node:path";

export const LANGS = ["id", "en"] as const;
export type Lang = (typeof LANGS)[number];
export const other = (lang: Lang): Lang => (lang === "id" ? "en" : "id");

export const ORIGIN = "https://goshare.azvya.dev";
export const REPO = "https://github.com/azvyae/goshare";
export const KOFI = "https://ko-fi.com/azvyae";
export const AZVYA: Record<Lang, string> = { id: "https://azvya.dev/", en: "https://azvya.dev/en" };

export const PATHS = {
    home: { id: "/", en: "/en/" },
    install: { id: "/unduh", en: "/en/install" },
    guides: { id: "/panduan", en: "/en/guides" },
    help: { id: "/bantuan", en: "/en/help" },
} as const satisfies Record<string, Record<Lang, string>>;
export type PageKey = keyof typeof PATHS;
export const PAGES = Object.keys(PATHS) as PageKey[];

/** Day the pages last changed in substance. */
export const UPDATED = "2026-12-31";

export const VERSION = readFileSync(join(import.meta.dir, "../../VERSION"), "utf8").trim();
const release = `${REPO}/releases/download/v${VERSION}`;
export const PACKAGES = {
    deb: `${release}/goshare_${VERSION}_amd64.deb`,
    rpm: `${release}/goshare-${VERSION}-1.x86_64.rpm`,
    arch: `${release}/goshare-${VERSION}-1-x86_64.pkg.tar.zst`,
    windows: `${release}/GoShare-${VERSION}-setup.exe`,
};
export type Kind = keyof typeof PACKAGES;
/** The systems where a command installs and removes it. On Windows people click, and the steps are in copy.ts. */
export type Typed = Exclude<Kind, "windows">;
/** What the files end in, as people know them. */
export const FILES: Record<Kind, string> = { deb: ".deb", rpm: ".rpm", arch: ".pkg.tar.zst", windows: ".exe" };
export const COMMANDS: Record<Typed, string> = {
    deb: `sudo apt install ./goshare_${VERSION}_amd64.deb`,
    rpm: `sudo dnf install ./goshare-${VERSION}-1.x86_64.rpm`,
    arch: `sudo pacman -U goshare-${VERSION}-1-x86_64.pkg.tar.zst`,
};
export const REMOVE: Record<Typed, string> = {
    deb: "sudo apt remove goshare",
    rpm: "sudo dnf remove goshare",
    arch: "sudo pacman -R goshare",
};

/** Where the file of an address is written. */
export const fileOf = (path: string) => (path.endsWith("/") ? `${path}index.html` : `${path}.html`);
/** Share image of an address. */
export const shareImage = (path: string) => `/og/${path.startsWith("/en/") ? "en" : "id"}-${path.replace(/^\/(en\/)?/, "") || "home"}.jpg`;
export const day = (lang: Lang, date: string) =>
    new Date(`${date}T00:00:00Z`).toLocaleDateString(lang === "id" ? "id-ID" : "en-GB", { dateStyle: "long", timeZone: "UTC" });

export const escape = (text: string) =>
    text.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;").replaceAll('"', "&quot;");
/** Text as HTML; what stands between backticks becomes code. */
export const rich = (text: string) => escape(text).replace(/`([^`]+)`/g, "<code>$1</code>");
