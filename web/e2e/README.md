# Tablet and phone end-to-end tests

Playwright specs that run the built UI with **iPad device profiles** (touch, Safari user agent, real iPad CSS viewports: 10th/11th gen portrait and landscape, mini, Pro 13" and a narrow Split View column) and **phone profiles** (360 px, the narrowest supported width, and an iPhone 15). `phone.spec.ts` checks that dashboards stack into one column that fits the screen and that cards can be reordered by tapping. CI runs them in **WebKit**, the engine behind every browser on iPadOS.

The API is answered in the browser from `api-mock.ts`, which generates responses from `api/openapi.yaml` and overrides a few fixtures, so no Go server or database is needed.

```sh
cd web
pnpm build
pnpm exec playwright install webkit      # once
pnpm test:e2e                            # WebKit
E2E_BROWSER=chromium pnpm test:e2e       # same profiles in Chromium, if WebKit is unavailable
E2E_SCREENSHOTS=shots pnpm test:e2e screenshots   # write screenshots of the key screens
```

What is checked on every main screen and device size:

- no horizontal page scroll;
- every control is at least 44 px (native checkboxes 24 px, WCAG 2.2 AA 2.5.8);
- form fields are at least 16 px, so Safari does not zoom on focus;
- touch flows: navigation sheet, command palette, dialogs inside the viewport, and dashboard editing (visible resize corner, move and resize by tapping).

Real-device behaviour that emulation cannot show (momentum scrolling, the virtual keyboard, Apple Pencil, trackpad) is listed in the pull request that introduced these tests.
