# Proposal

## Why

The home hero carousel now changes slide every 2 seconds, and nothing on screen says when the next change comes, so each switch feels abrupt. The slide dots show only which slide is current. A visible countdown to the next slide, and a little life in each still slide, make the fast rotation read as deliberate.

## What Changes

- The carousel's slide buttons look like a row of progress segments instead of dots:
  - slides already shown are full, the current slide's segment fills over the 2-second interval, later slides are empty;
  - after the last slide the row resets with the first slide;
  - while the carousel is paused (hover, focus, hidden page) the fill freezes, and when rotation resumes the fill and the 2-second wait restart together;
  - when rotation is stopped (after any control or swipe, or under reduced motion) the current segment is solid and nothing fills.
- The active home-carousel slide's backdrop zooms in slowly (to 105%) while rotation runs, and freezes or stops with it. The title page's backdrop does not zoom.
- Both effects animate only `transform`, and neither runs when the user prefers reduced motion.
- Unchanged: the slide buttons' labels, `aria-current`, keyboard use, the 2-second interval, pause and stop rules, swiping and image loading.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `release-browsing-ui`: adds requirements for the hero carousel's progress segments and its backdrop zoom.

## Impact

- **Depends on:** the merged `home-hero-carousel` and `speed-up-hero-carousel` changes. No unmerged change.
- **Frontend:**
  - `components/catalog/HeroCarousel.tsx`: segment markup and a rotation-state attribute that the CSS reads.
  - `app/globals.css`: fill and zoom keyframes, paused and reduced-motion rules.
  - `components/catalog/Hero.tsx` and `components/catalog/HeroBackdrop.tsx`: zoom turned on for home-carousel slides only.
- **Dependencies, APIs, Go code:** none. No new client JavaScript beyond a few attributes; home first-load JS stays within its 200 KB budget.
- **External accounts or manual steps:** none.
- **Tests:** Vitest for the rotation state and segment states; Playwright for the fill pausing, reduced motion, no zoom on the title page, and axe in both themes.
