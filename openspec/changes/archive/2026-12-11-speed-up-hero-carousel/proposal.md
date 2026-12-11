# Proposal

## Why

The home hero carousel advances every 7 seconds, so a visitor who doesn't interact sees only one or two of this week's titles before scrolling past. The owner wants the carousel to cycle through the week's titles much faster, every 2 seconds.

## What Changes

- The hero carousel's auto-advance interval changes from 7 seconds to 2 seconds.
- Everything else about the carousel's motion stays as it is:
  - it pauses while hovered, focused or hidden;
  - it stops after any interaction until the user presses play;
  - it never advances on its own under reduced motion;
  - automatic slide changes are not announced to screen readers.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `release-browsing-ui`: "Hero carousel motion" advances every 2 seconds instead of 7.

## Impact

- **Depends on:** the merged `home-hero-carousel` change (PR #48). No unmerged change.
- **Frontend:** `components/catalog/HeroCarousel.tsx` (the `ADVANCE_MS` constant and its comment).
- **Tests:** `components/catalog/HeroCarousel.test.tsx` and `e2e/ui/home-carousel.spec.ts` move from 7 s to 2 s.
- **Dependencies, APIs, Go code:** none.
- **External accounts or manual steps:** none.
