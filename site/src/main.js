import { gsap } from "gsap";
import { ScrollTrigger } from "gsap/ScrollTrigger";
import { ios } from "./motion/ios.js";
import { presets, project, rubberBand } from "./motion/smooth.js";
import { createSpringValue, createVelocityTracker } from "./motion/web.js";

gsap.registerPlugin(ScrollTrigger);
const calm = matchMedia("(prefers-reduced-motion: reduce)").matches;
const narrow = matchMedia("(max-width: 760px)");
const { ticker } = gsap;
const clamp = (x, low, high) => Math.min(high, Math.max(low, x));

for (const button of document.querySelectorAll("[data-copy]")) {
    const label = button.textContent;
    let timer;
    button.addEventListener("click", async () => {
        await navigator.clipboard.writeText(button.dataset.copy);
        button.textContent = button.dataset.done;
        clearTimeout(timer);
        timer = setTimeout(() => (button.textContent = label), 1600);
    });
}

const menu = document.querySelector(".small-menu");
document.addEventListener("click", (event) => menu.contains(event.target) || (menu.open = false));
document.addEventListener("keydown", (event) => event.key === "Escape" && (menu.open = false));

// The download buttons. Browsers say which Linux this is less and less; Debian's package fits most, and the button
// says what it is for.
const { userAgent } = navigator;
const kindHere = [["windows", /Windows NT/], ["deb", /Ubuntu|Debian|Mint/i], ["rpm", /Fedora/i], ["arch", /\bArch\b|Manjaro/i]].find(([, name]) => name.test(userAgent))?.[0] ?? "deb";
const picks = [...document.querySelectorAll(".pick")].map(downloads);
const packs = document.querySelector(".packs");
if (packs) {
    const status = packs.querySelector("[role=status]");
    const turn = (kind) => {
        for (const run of packs.querySelectorAll(".run")) run.classList.toggle("on", run.dataset.run === kind);
        for (const pick of picks) pick.choose(kind);
    };
    const follow = () => {
        const kind = location.hash.slice(1);
        if (picks[0].link(kind)) turn(kind);
    };
    turn(kindHere);
    follow();
    addEventListener("hashchange", follow);
    packs.addEventListener("click", (event) => {
        const kind = event.target.closest("[data-kind]")?.dataset.kind;
        if (kind) turn(kind);
        if (event.target.closest(".pick a")) status.textContent = status.dataset.text;
    });
    // Someone pressed the button on another page. Opening or reloading this page downloads nothing.
    const wanted = sessionStorage.getItem("download");
    sessionStorage.removeItem("download");
    if (wanted && picks[0].link(wanted)) {
        turn(wanted);
        status.textContent = status.dataset.text;
        location.href = picks[0].link(wanted).href;
    }
}

/** The menu grows out of the arrow it belongs to, and can be turned around on its way. */
function downloads(pick) {
    const [main, arrow, menu] = [".btn", ".else", "ul"].map((s) => pick.querySelector(s));
    const link = (kind) => [...menu.querySelectorAll("a")].find((a) => a.dataset.kind === kind);
    const choose = (kind) => {
        const a = link(kind);
        main.href = a.href;
        main.dataset.kind = kind;
        main.querySelector("span").textContent = `${pick.dataset.for} ${a.dataset.name}`;
        for (const other of menu.querySelectorAll("a")) other.toggleAttribute("aria-current", other === a);
    };
    const draw = (x) => {
        menu.style.transform = `scale(${0.2 + 0.8 * x})`;
        menu.style.opacity = clamp(x * 1.6, 0, 1);
    };
    const size = createSpringValue(0, draw, { ticker, epsilon: 0.001 });
    const turn = (open) => {
        arrow.setAttribute("aria-expanded", open);
        if (open) pick.classList.add("open");
        const rest = () => open || pick.classList.remove("open");
        if (!calm) return size.to(open ? 1 : 0, { spring: open ? ios.menuIn : ios.menuOut, onRest: rest });
        size.set(open ? 1 : 0);
        rest();
    };
    const isOpen = () => arrow.getAttribute("aria-expanded") === "true";
    arrow.addEventListener("click", () => turn(!isOpen()));
    menu.addEventListener("click", () => turn(false));
    document.addEventListener("click", (event) => isOpen() && !pick.contains(event.target) && turn(false));
    pick.addEventListener("focusout", (event) => isOpen() && event.relatedTarget && !pick.contains(event.relatedTarget) && turn(false));
    pick.addEventListener("keydown", (event) => {
        if (event.key !== "Escape" || !isOpen()) return;
        turn(false);
        arrow.focus();
    });
    if (!("here" in pick.dataset)) {
        if (!/Android|iPhone|iPad|Mobile/.test(userAgent)) choose(kindHere); // a phone only gets to read about it
        pick.addEventListener("click", (event) => {
            const kind = event.target.closest("a")?.dataset.kind;
            if (kind && !event.ctrlKey && !event.metaKey && !event.shiftKey) sessionStorage.setItem("download", kind);
        });
    }
    return { link, choose };
}

// The heading being read, in the list of contents.
const entries = [...document.querySelectorAll(".contents a")].map((link) => [link, document.getElementById(link.hash.slice(1))]);
if (entries.length) {
    const mark = () => {
        const at = entries.findLastIndex(([, heading]) => heading.getBoundingClientRect().top < innerHeight * 0.35);
        entries.forEach(([link], i) => link.classList.toggle("here", i === Math.max(0, at)));
    };
    addEventListener("scroll", mark, { passive: true });
    mark();
}

/**
 * The line between the phone's side and the computer's. A file pushes it out like a skin, up to a point, then
 * slips through and the line swings back on a loose spring.
 */
function membrane(section, edgeOf, reach) {
    const path = section.querySelector(".skin path");
    const LIMIT = 130;
    let at = 0;
    let through = false;
    let box = { w: 0, h: 0, edge: 0 };
    const draw = (b) => {
        const { w, h, edge } = box;
        const [near, far] = [at - reach, at + reach];
        // Where the curve leaves the line, and how broad its front is.
        const [foot, front] = [reach * 0.42, reach * 0.62];
        path.setAttribute(
            "d",
            narrow.matches
                ? `M0 ${h}V${edge}H${near}C${at - foot} ${edge} ${at - front} ${edge - b} ${at} ${edge - b}S${at + foot} ${edge} ${far} ${edge}H${w}V${h}Z`
                : `M0 0H${edge}V${near}C${edge} ${at - foot} ${edge + b} ${at - front} ${edge + b} ${at}S${edge} ${at + foot} ${edge} ${far}V${h}H0Z`,
        );
    };
    const swing = createSpringValue(0, draw, { ticker, spring: { response: 0.42, dampingRatio: 0.24 } });
    const measure = () => {
        box = { w: section.clientWidth, h: section.clientHeight, edge: edgeOf() };
        draw(swing.x);
    };
    section.classList.add("live");
    measure();
    new ResizeObserver(measure).observe(section);
    return {
        box: () => box,
        /** `lead` is how far the file's front is past the line, `along` where on the line it pushes. */
        push(lead, along) {
            if (lead <= 0) {
                if (!through && !swing.moving && swing.x) swing.set(0);
                through = false;
                return;
            }
            if (through) return;
            at = along;
            if (lead > LIMIT) {
                through = true;
                swing.to(0);
            } else swing.set(lead + rubberBand(lead, 90)); // a little ahead of the file, so the skin shows around it
        },
        release() {
            if (!through) swing.to(0);
        },
    };
}

const hero = document.querySelector(".hero");
if (hero) play(hero);
const ways = document.querySelector(".ways");
if (ways) cross(ways);

/** The photo follows the finger, and is thrown: where it would land decides whether it is sent. */
function play(stage) {
    const $ = (s) => stage.querySelector(s);
    const [shot, slot, win, phone, row, bar, say, status] = [".shot", ".slot", ".window", ".phone", ".ask", ".track i", ".say", "[role=status]"].map($);
    const note = row.querySelector("small");
    const [hint, offer] = [say.textContent, note.innerHTML];
    const { asks, waiting, sending, sent, declined } = stage.dataset;
    const edgeOf = () => (narrow.matches ? win.offsetTop + win.offsetHeight : stage.clientWidth / 2);
    stage.style.setProperty("--edge", `${edgeOf()}px`);
    const skin = membrane(stage, edgeOf, 300);

    /** Where the photo rests, inside the section. */
    let rest;
    const measure = () => {
        const s = stage.getBoundingClientRect();
        const r = slot.getBoundingClientRect();
        rest = { x: r.left - s.left + r.width / 2, y: r.top - s.top + r.height / 2, w: r.width, h: r.height };
    };
    const at = { x: 0, y: 0, size: 1, seen: 1 };
    let held = false;
    const draw = () => {
        shot.style.transform = `translate3d(${at.x}px, ${at.y}px, 0) scale(${at.size}) rotate(${clamp(at.x * 0.025, -9, 9)}deg)`;
        shot.style.opacity = clamp(at.seen, 0, 1);
        if (!rest || at.seen < 0.05) return;
        const { edge } = skin.box();
        if (narrow.matches) skin.push(edge - (rest.y + at.y - (rest.h / 2) * at.size), rest.x + at.x);
        else skin.push(rest.x + at.x + (rest.w / 2) * at.size - edge, rest.y + at.y);
    };
    const value = (key, epsilon) => createSpringValue(at[key], (v) => ((at[key] = v), draw()), { epsilon, ticker });
    const [x, y, size, seen] = [value("x"), value("y"), value("size", 0.001), value("seen", 0.004)];
    const fill = createSpringValue(0, (v) => (bar.style.transform = `scaleX(${clamp(v, 0, 1)})`), { epsilon: 0.001, ticker });
    const [vx, vy] = [createVelocityTracker(), createVelocityTracker()];
    const wait = (ms) => new Promise((done) => setTimeout(done, ms));
    measure();
    new ResizeObserver(measure).observe(stage);

    /** Would the photo's middle be on the computer's side? */
    const across = (dx, dy) => {
        const { edge } = skin.box();
        return narrow.matches ? rest.y + dy < edge : rest.x + dx > edge;
    };
    const home = (velocity = {}) => {
        x.to(0, { velocity: velocity.x, spring: presets.snappy });
        y.to(0, { velocity: velocity.y, spring: presets.snappy });
        size.to(1);
        skin.release();
    };

    function send(velocity = {}) {
        shot.disabled = true;
        row.className = "row ask";
        row.hidden = false;
        note.innerHTML = offer;
        fill.set(0);
        // Into the row that now waits for an answer.
        const r = row.getBoundingClientRect();
        const s = stage.getBoundingClientRect();
        x.to(r.left - s.left + 28 - rest.x, { velocity: velocity.x });
        y.to(r.top - s.top + r.height / 2 - rest.y, { velocity: velocity.y });
        size.to(0.14);
        seen.to(0, { spring: { response: 0.75, dampingRatio: 1 } });
        if (!calm) gsap.from(row, { autoAlpha: 0, y: -12, duration: 0.45, delay: 0.12, ease: "power3.out", clearProps: "all" });
        say.textContent = waiting;
        status.textContent = asks;
    }

    async function back(words) {
        say.textContent = status.textContent = words;
        await wait(1700);
        for (const v of [x, y]) v.set(0);
        size.set(0.8);
        size.to(1, { spring: ios.popoverIn });
        seen.to(1);
        shot.disabled = false;
        say.textContent = hint;
    }

    row.querySelector(".yes").addEventListener("click", async () => {
        row.classList.add("busy");
        say.textContent = sending;
        for (const [part, words] of [
            [0.38, "1.6"],
            [0.74, "3.1"],
            [1, "4.2"],
        ]) {
            note.textContent = `Receiving from Phone · ${words} MB of 4.2 MB`;
            fill.to(part, { spring: { response: 0.6, dampingRatio: 1 } });
            await wait(430);
        }
        row.classList.replace("busy", "done");
        note.textContent = "Received from Phone";
        back(sent);
    });
    row.querySelector(".no").addEventListener("click", () => {
        row.classList.add("done");
        note.textContent = "Declined, from Phone";
        back(declined);
    });

    let from = null;
    let moved = 0;
    shot.addEventListener("pointerdown", (event) => {
        if (shot.disabled || event.button) return;
        shot.setPointerCapture(event.pointerId);
        x.hold();
        y.hold();
        held = true;
        from = { x: event.clientX, y: event.clientY };
        moved = 0;
        vx.reset();
        vy.reset();
        size.to(1.05, { spring: ios.menuIn });
    });
    shot.addEventListener("pointermove", (event) => {
        if (!from) return;
        const [dx, dy] = [event.clientX - from.x, event.clientY - from.y];
        moved = Math.max(moved, Math.hypot(dx, dy));
        x.drag(dx);
        y.drag(dy);
        vx.add(event.clientX);
        vy.add(event.clientY);
    });
    const release = (event) => {
        if (!from) return;
        from = null;
        const velocity = { x: vx.read(), y: vy.read() };
        // A press without movement is a click, which comes next.
        if (event.type === "pointercancel" || moved < 6) return home();
        if (across(project(at.x, velocity.x, 0.99), project(at.y, velocity.y, 0.99))) send(velocity);
        else home(velocity);
    };
    shot.addEventListener("pointerup", release);
    shot.addEventListener("pointercancel", release);
    shot.addEventListener("click", () => {
        if (moved >= 6) return (moved = 0);
        if (!shot.disabled) send();
    });

    if (calm) return;
    // One arrival: the devices come up, the headline closes on the line, and the photo leans on it once.
    const [left, right] = stage.querySelectorAll("h1 span");
    const side = narrow.matches ? 0 : 60;
    gsap.timeline({ defaults: { duration: 1, ease: "expo.out", clearProps: "transform" }, onComplete: measure })
        .from(left, { x: -side }, 0)
        .from(right, { x: side }, 0)
        .from(phone, { y: 150 }, 0.05)
        .from(win, { y: 110 }, 0.15);
    gsap.delayedCall(1.5, () => {
        if (held || shot.disabled) return;
        measure();
        const { edge } = skin.box();
        const lean = narrow.matches ? [0, edge - (rest.y - rest.h / 2) - 62] : [edge - (rest.x + rest.w / 2) + 62, 0];
        const go = { spring: { response: 0.7, dampingRatio: 1 } };
        x.to(lean[0], go);
        y.to(lean[1], go);
        gsap.delayedCall(0.62, () => held || shot.disabled || home());
    });
}

/** Scrolling carries a photo to the computer and a document to the phone, on two arcs through the same line. */
function cross(section) {
    const lane = section.querySelector(".lane");
    const [photo, paper] = section.querySelectorAll(".fly");
    const skin = membrane(section, () => section.clientWidth / 2, 170);
    if (calm || narrow.matches) return;
    gsap.set([photo, paper], { translate: "none", rotate: 0 });
    const trip = { p: 0 };
    const place = () => {
        const half = Math.min(section.clientWidth * 0.36, 520);
        const { p } = trip;
        const middle = lane.offsetHeight / 2;
        const px = -half + p * half * 2;
        const py = -20 - Math.sin(p * Math.PI) * 46;
        gsap.set(photo, { x: px, y: py, rotation: -9 + p * 18 });
        gsap.set(paper, { x: -px, y: 26 + Math.sin(p * Math.PI) * 40, rotation: 8 - p * 16 });
        skin.push(px + 46, middle + py);
    };
    place();
    gsap.to(trip, { p: 1, ease: "none", onUpdate: place, scrollTrigger: { trigger: lane, start: "top 82%", end: "bottom 22%", scrub: 0.6 } });
}
