import { ios } from "./motion/ios.js";
import { presets, project } from "./motion/smooth.js";
import { createSpringValue, createVelocityTracker } from "./motion/web.js";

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

const stage = document.querySelector(".stage");
if (stage) play(stage);

/** The photo follows the finger, and is thrown: where it would land decides whether it is sent. */
function play(stage) {
    const $ = (s) => stage.querySelector(s);
    const [shot, win, row, bar, say, status] = [".shot", ".window", ".ask", ".track i", ".say", "[role=status]"].map($);
    const note = row.querySelector("small");
    const [hint, offer] = [say.textContent, note.innerHTML];
    const { asks, waiting, sending, sent, declined } = stage.dataset;
    const at = { x: 0, y: 0, size: 1, seen: 1 };
    const draw = () => {
        shot.style.transform = `translate3d(${at.x}px, ${at.y}px, 0) scale(${at.size}) rotate(${at.x * 0.02}deg)`;
        shot.style.opacity = Math.min(1, Math.max(0, at.seen));
    };
    const value = (key, epsilon) => createSpringValue(at[key], (v) => ((at[key] = v), draw()), { epsilon });
    const [x, y, size, seen] = [value("x"), value("y"), value("size", 0.001), value("seen", 0.004)];
    const fill = createSpringValue(0, (v) => (bar.style.transform = `scaleX(${Math.min(1, Math.max(0, v))})`), { epsilon: 0.001 });
    const [vx, vy] = [createVelocityTracker(), createVelocityTracker()];
    const wait = (ms) => new Promise((done) => setTimeout(done, ms));

    /** Would the photo's middle be over the part of the window the phone leaves free? */
    const over = (dx, dy) => {
        const w = win.getBoundingClientRect();
        const s = stage.getBoundingClientRect();
        const cx = s.left + shot.offsetLeft + shot.offsetWidth / 2 + dx;
        const cy = s.top + shot.offsetTop + shot.offsetHeight / 2 + dy;
        const phone = $(".phone").getBoundingClientRect();
        return cx > phone.right - 24 && cx < w.right + 260 && cy > w.top - 160 && cy < w.bottom + 160;
    };

    const home = (velocity = {}) => {
        x.to(0, { velocity: velocity.x, spring: presets.snappy });
        y.to(0, { velocity: velocity.y, spring: presets.snappy });
        size.to(1);
    };

    async function send(velocity = {}) {
        shot.disabled = true;
        row.className = "row ask";
        row.hidden = false;
        note.innerHTML = offer;
        fill.set(0);
        // Into the row that now waits for an answer.
        const r = row.getBoundingClientRect();
        const s = stage.getBoundingClientRect();
        x.to(r.left - s.left + 26 - shot.offsetLeft - shot.offsetWidth / 2, { velocity: velocity.x });
        y.to(r.top - s.top + r.height / 2 - shot.offsetTop - shot.offsetHeight / 2, { velocity: velocity.y });
        size.to(0.12);
        seen.to(0, { spring: { response: 0.55, dampingRatio: 1 } });
        row.animate({ opacity: [0, 1], transform: ["translateY(-10px)", "none"] }, { duration: 420, easing: "cubic-bezier(.16,1,.3,1)" });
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
        for (const [part, words] of [[0.38, "1.6"], [0.74, "3.1"], [1, "4.2"]]) {
            note.textContent = `Receiving from Iris · ${words} MB of 4.2 MB`;
            fill.to(part, { spring: { response: 0.6, dampingRatio: 1 } });
            await wait(430);
        }
        row.classList.replace("busy", "done");
        note.textContent = "Received from Iris";
        back(sent);
    });
    row.querySelector(".no").addEventListener("click", () => {
        row.classList.add("done");
        note.textContent = "Declined, from Iris";
        back(declined);
    });

    let from = null;
    let moved = 0;
    shot.addEventListener("pointerdown", (event) => {
        if (shot.disabled || event.button) return;
        shot.setPointerCapture(event.pointerId);
        x.hold();
        y.hold();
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
        stage.classList.toggle("near", over(at.x, at.y));
    });
    const release = (event) => {
        if (!from) return;
        from = null;
        stage.classList.remove("near");
        const velocity = { x: vx.read(), y: vy.read() };
        // A press without movement is a click, which comes next.
        if (event.type === "pointercancel" || moved < 6) return home();
        if (over(project(at.x, velocity.x, 0.99), project(at.y, velocity.y, 0.99))) send(velocity);
        else home(velocity);
    };
    shot.addEventListener("pointerup", release);
    shot.addEventListener("pointercancel", release);
    shot.addEventListener("click", () => {
        if (moved >= 6) return (moved = 0);
        if (!shot.disabled) send();
    });
}
