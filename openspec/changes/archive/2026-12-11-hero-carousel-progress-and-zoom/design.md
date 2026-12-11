# Design

## Context

`HeroCarousel` (`components/catalog/HeroCarousel.tsx`) is a small client component around server-rendered slides. It keeps `active`, a `rotating` flag (not stopped, hovered, focused or hidden), and one `setTimeout(ADVANCE_MS)` that an effect re-arms whenever `rotating` or `active` changes. Slides out of view get `inert`. Slide buttons are `h-10 w-7` buttons holding a dot `span`. `HeroBackdrop` is shared by the home hero and the title page. Card motion is CSS only (`app/globals.css`), animates `transform` and `opacity`, and is switched off under `prefers-reduced-motion: reduce`.

No `internal/` package is involved: this is client-only presentation.

## Goals / Non-Goals

**Goals:**
- The fill and the zoom stay in step with the existing timer, and add no meaningful client JavaScript.

**Non-Goals:**
- Changing the interval, the pause and stop rules, slide selection or image loading.
- Zooming any backdrop outside the home carousel.

## Decisions

### D1. The timer stays the source of truth; animations follow it

The existing `setTimeout` keeps advancing slides. The fill and the zoom are CSS animations of the same 2-second length, driven by state the component exposes.

- **Rejected: advance on the fill's `animationend`.** One clock instead of two, but Playwright's `page.clock` does not drive CSS animations and jsdom does not run them, so the existing timing tests in both suites would lose their deterministic control.
- **Rejected: resume the timer with the remaining time.** The timer would need start-time bookkeeping, and the frozen CSS fill and a JS remainder can still drift apart. Restarting both on resume (D3) is simpler and, at 2 seconds, barely visible.

### D2. State is exposed as data attributes and styled in CSS

The carousel root gets `data-rotation="running" | "paused" | "stopped"`:
- `running`: rotating on its own;
- `paused`: not stopped, but hovered, focused or hidden;
- `stopped`: the user stopped it, or reduced motion.

Each slide button's bar gets `data-segment="done" | "current" | "next"` from its index relative to `active`. CSS draws `done` full, `next` empty, and `current` filling (running), frozen (paused, `animation-play-state: paused`) or full (stopped). This keeps the change to a few attributes, so home first-load JS barely moves.

### D3. Restart on resume by alternating keyframe names

A CSS animation restarts when its `animation-name` changes. The root carries `data-cycle="a" | "b"`, which flips each time rotation goes from paused or stopped to running. The CSS uses identical keyframes under two names (`hero-fill-a`/`hero-fill-b`, `hero-zoom-a`/`hero-zoom-b`) and picks one by `data-cycle`. Resuming therefore restarts the fill and the zoom at the same moment the effect re-arms the 2-second timer, without remounting any element or image.

A slide change needs no flip: the new current segment and the newly visible slide start matching the animated selectors, so their animations start from zero.

### D4. Segments, stories style

- The button keeps its `h-10 w-7` hit area (over the 24 px minimum target size), label and `aria-current`. Only the inner `span` changes from a dot to a thin bar (`h-1.5`, full width of the button, small gap between buttons).
- The fill is a child element scaled with `transform: scaleX(0 -> 1)` from the left (`transform-origin: left`).
- Each segment is an outlined bar: a 1 px inset ring in `muted-foreground` at 70% around a transparent inside, filled with `signal-ink`. Measured against the page background the controls sit on, the ring is 5.35:1 (dark) and 3.40:1 (light) and the fill 11.80:1 and 5.58:1, so every state keeps at least 3:1 non-text contrast. axe does not check this.
- **Rejected: a solid track with a `primary` fill.** In the light theme `primary` is 1.62:1 against the page (the old dots had this gap too), and no solid track colour reaches 3:1 against both the cream page and a dark fill.
- After the last slide, wrapping makes slide 1 current, so every segment except the first is empty again.

### D5. The zoom lives on the home carousel only

`HeroBackdrop` gains an optional `zoom` prop, off by default; `Hero` passes it for carousel slides only. With it, the image gets `data-hero-zoom`. CSS animates it (`scale(1 -> 1.05)`, `linear`, 2 s, `forwards`) only under `[data-rotation='running']` or `[data-rotation='paused']`, and only inside a slide that is not `inert`. The title page and a single-title home banner never set it. The panel already clips overflow, so the zoom never changes layout.

### D6. Reduced motion

Under `prefers-reduced-motion: reduce` the carousel is already `stopped`. The CSS also sets `animation: none` on the fill and the zoom inside that media query, so no animation can run even if a later change lets a reduced-motion carousel rotate.

## Risks / Trade-offs

- [When the user stops rotation mid-slide, removing the zoom snaps the backdrop from up to 105% back to 100%] → At most a 5% change on a dimmed background image, at the moment the user is interacting. Accepted; a transition cannot ease a removed animation without extra JavaScript.
- [Zooming the first slide's backdrop, a possible LCP element] → `transform` animations are composited and do not delay LCP or add layout shift. The Lighthouse job on `/` stays the gate.
- [Two clocks, timer and CSS, can drift by a frame or two] → Both restart together on every slide change and every resume, so drift never accumulates past one slide.
- [Hidden tabs throttle CSS animations] → The carousel is already `paused` while hidden, and resuming restarts both.
