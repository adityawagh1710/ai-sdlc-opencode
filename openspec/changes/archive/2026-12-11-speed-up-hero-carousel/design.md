# Design

## Context

`HeroCarousel` (`components/catalog/HeroCarousel.tsx`) schedules the next slide with one `setTimeout` of `ADVANCE_MS` after each slide change. Slides change with a smooth horizontal scroll, which takes about half a second. No `internal/` package is involved: this is client-only UI timing.

## Goals / Non-Goals

**Goals:**
- Auto-advance every 2 seconds.

**Non-Goals:**
- Changing pause, stop, reduced-motion or announcement behaviour.
- Changing the slide transition or the number of slides.

## Decisions

### 1. Interval of 2 seconds, set by the owner

The interval drops from 7 s to 2 s as a single constant change. Rotation still uses one timer per slide, so the timer restarts after every change and pausing keeps working unchanged.

- **Alternative: 4 s.** Suggested during exploration as a balance between rotation speed and readability. Not chosen: the owner explicitly chose 2 s.
- **Deviation from the earlier design:** `home-hero-carousel` chose 7 s so each slide's title, platforms, date, countdown and watchlist button could be read before it moved. This change deliberately gives that up for faster rotation.

## Risks / Trade-offs

- [About 0.5 s of each 2 s cycle is the scroll animation, leaving about 1.5 s of a still slide; most visitors can read the title but not the full slide] → Hovering or focusing pauses rotation, and any interaction stops it, so a visitor who wants to read a slide can hold it.
- [Touch screens have no hover pause, so a slide can change just before a tap on its watchlist button] → Touching the carousel stops rotation at once; the tap that lands still acts on the slide under the finger. Accepted with the 2 s choice.
- [Constant fast motion near the top of the page] → The visible pause button (WCAG 2.2.2) and the reduced-motion rule are unchanged.
