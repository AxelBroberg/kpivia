# 40. Desktop density follows the pointer type

Date: 2026-12-22

## Status

Accepted

## Context

The web UI was sized with touch targets in mind (44 px controls, 16 px text
scale). On a desktop screen with a mouse it reads as zoomed in and wastes
space.

## Decision

When the primary pointer is fine (`@media screen and (pointer: fine)`), the root
font size is 87.5 % (1rem = 14 px), which scales text, spacing and controls
together. Small text has a floor in pixels, and the 44 px touch target
(`h-11`, `min-h-11`, `size-11`) becomes 36 units of the 16 px scale, 31.5 px on
screen. Touch devices and print are unchanged.

## Consequences

- One switch in `web/src/index.css`; components keep using the same utilities.
- Sizes in `rem` are smaller on desktop. Code must not assume 1rem is 16 px.
- The percentage still respects the browser's own font size setting.
