# Branding and white-labelling

**Admin > Branding** (`/admin/branding`) needs `settings.manage`. Changes are
audited (`branding.update`, `branding.logo.update`, `branding.logo.delete`).

| Setting | Effect |
|---|---|
| Product name | Replaces "Kpivia" in the header, the page title and in emails (subject and body). |
| Logo | Shown in the sidebar and on the sign-in pages instead of the Kpivia mark. PNG, JPEG, WebP or SVG, up to 256 KiB. |
| Brand colour | Buttons, links, focus rings and active navigation. `#rrggbb`. Text on it is black or white, whichever reads better. |
| Brand colour, dark theme | Optional; without it a lighter shade of the brand colour is used. |
| Font | A preset of system fonts: System, Humanist, Serif or Monospace. Nothing is downloaded. |
| Email header and footer | Plain text before and after the body of every email. |

The sign-in page and embedded pages need the branding before anyone is signed
in, so `GET /api/v1/branding` and `GET /api/v1/branding/logo` are public. They
expose only what is shown on screen anyway.

## Logos and security

- The image type is detected from its bytes, not from what the browser says.
- SVGs containing scripts, event handlers, styles, `foreignObject`, entities or
  `javascript:` links are refused. The logo is served with
  `Content-Security-Policy: sandbox`, `nosniff`, and shown only through `<img>`,
  where nothing in an SVG runs.
- Colours are validated as `#rrggbb` on the server and in the browser before
  they reach CSS; fonts are keys of fixed presets, never URLs. Product name and
  email text may not contain control characters, so they cannot add mail
  headers.

## Embeds that match the host application

Embedded pages (`/embed/...`) use the instance branding. A host application can
override colour and font per frame with URL parameters:

```
/embed/dashboards/<id>?accent=%230a7d5a&font=system
```

`accent` is a `#rrggbb` colour (the hash may be left out) and `font` is one of
`system`, `humanist`, `serif` or `mono`. Anything else is ignored. The light or
dark theme still follows the host's theme message (see
[Microsoft 365](microsoft-365.md)).

## Not covered

The wording of the interface (it says "Kpivia" in a few places such as the
welcome text) is not replaced, and emails stay plain text. Per-template
subjects and HTML emails are not configurable.
