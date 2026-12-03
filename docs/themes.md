# Themes

This page explains the look of the console: the nine themes and the two surface styles you can pick, the two
languages, where your choice is kept, and, for whoever wants to add one, how a theme is built: a contract of colour
roles, one file per theme, and the tests that keep every theme readable.

![The theme menu](screenshots/17-themes.png)

## Choosing

The header has three menus: **Language**, **Theme** and your **account**. The theme menu lists the themes and,
below them, the **surface**:

| Surface | What it looks like |
|---|---|
| **Flat** | Solid fills and one-pixel lines |
| **With volume** | Bevels, gradients and shadows: raised buttons, sunken fields, title bars |

Every theme works in both. Each theme starts in the surface it was drawn for; once you pick a surface, your pick
holds across themes.

- On the first visit the console follows the browser: **Steel** when it asks for a light scheme, **Graphite** for a
  dark one.
- The choice is kept **in the browser** (local storage), per browser, not in your account: another computer starts
  from the browser's preference again. It also applies to the sign-in page.

## The nine themes

| Theme | Scheme | Starts as | Look |
|---|---|---|---|
| **Steel** | light | flat | Cool grey panels, a slate header, an amber marker |
| **Graphite** | dark | flat | Neutral dark panels, light blue actions, an amber marker |
| **Tape** | dark | flat | The green of a tape library's status lamps |
| **High contrast** | dark | flat | Black, white and yellow only |
| **Windows XP** | light | with volume | Blue bars, a cream window face, Tahoma |
| **Windows 98** | light | with volume | A grey window face, navy title bars, a teal desktop |
| **Mac OS** | light | flat | White windows on pale grey, a blue accent, the system typeface, rounded corners |
| **Mac OS Dark** | dark | flat | The same in dark |
| **Matrix** | dark | flat | Phosphor green on black, a terminal typeface |

| Windows XP | Mac OS Dark |
|---|---|
| ![The Windows XP theme](screenshots/19-theme-windows-xp.png) | ![The Mac OS Dark theme](screenshots/20-theme-macos-dark.png) |

| Matrix | Windows 98 |
|---|---|
| ![The Matrix theme](screenshots/21-theme-matrix.png) | ![The Windows 98 theme](screenshots/22-theme-windows-98.png) |

## Languages

**English** and **Português (Brasil)**. On the first visit the console takes Portuguese when the browser's language
is Portuguese, English otherwise; the *Language* menu changes it at once, and the choice is kept in the browser.

![The console in Portuguese](screenshots/18-portuguese.png)

The source strings are English. Every string of the interface goes through `t('…')` and has its line in
`frontend/src/locales/pt-BR/ui.js`; the fixed messages of the API are in `server.js` beside it. A test
(`i18n.test.js`) fails when a string of the interface has no translation. The option names and help texts of rclone
providers are rclone's own and stay in English.

## Sizes

Everything is sized in `rem`. The root size is 14 px, 16 px on a screen at least 2 400 px wide and 24 px from
3 600 px, so the console keeps its proportions on a large display. Typefaces (IBM Plex Sans and IBM Plex Mono) and
icons are bundled in the binary: nothing is loaded from another host.

## How a theme is built

| File | What |
|---|---|
| `frontend/src/themes/contract.css` | The **contract**: the list of roles every theme must set |
| `frontend/src/themes/<id>.css` | One theme: one rule, `:root[data-theme='<id>']`, that gives a value to every role and to nothing else |
| `frontend/src/themes.js` | The list of themes (id, name, light or dark, the surface it starts in) |
| `frontend/src/style.css` | Imports every theme file; all other styles use the roles, never a colour |

The roles:

| Group | Roles |
|---|---|
| Page and panels | `--color-page`, `--color-surface` and its variants, `--color-row-alt`, `--color-row-hover`, `--color-line`, `--color-line-strong`, `--color-backdrop` |
| Text | `--color-fg`, `--color-fg-strong`, `--color-fg-muted`, `--color-link` |
| Fields and focus | `--color-field`, `--color-field-line`, `--color-focus` |
| Actions | `--color-action` and its variants with `--color-on-action`, `--color-danger`, `--color-danger-hover`, `--color-on-danger` |
| Header and navigation | `--color-header`, `--color-on-header`, `--color-on-header-muted`, `--color-header-bar`, `--color-nav`, `--color-on-nav`, `--color-nav-active`, `--color-on-nav-active` |
| Status | `--color-ok`, `--color-err`, `--color-warn`, `--color-info` and the `-soft` background of each |
| Volume | `--color-edge-light`, `--color-edge-dark`, `--color-shade`, `--paint-page` (the wallpaper of the sign-in page) |
| Type and shape | `--font-sans`, `--font-mono`, `--radius` |

Corners come from `--radius`: zero in every theme except Windows XP, Mac OS and Mac OS Dark. No style has a radius
of its own.

## The tests

`frontend/src/themes.test.js` runs with `make check` and fails when:

- a theme does not set a role of the contract, or sets something that is not in it;
- a pair of text and background has a contrast below **7:1** (WCAG AAA), in either surface style;
- a control's line or the focus ring has a contrast below **3:1** against what is behind it;
- a theme names a starting surface the console does not have.

So a theme cannot be merged half done, and cannot be unreadable.

## Adding a theme

1. Copy a theme file to `frontend/src/themes/<id>.css` and change the selector to `:root[data-theme='<id>']`.
2. Give every role its value.
3. Add its `@import` to `frontend/src/style.css`.
4. Add its line to the list in `frontend/src/themes.js`.
5. Run `make check`: the tests tell you which role is missing and which pair is below the contrast.

No other file changes: components do not know which themes exist.

## Limits

- Themes are compiled into the binary: adding one means building go-webbackup. There is no theme upload and no
  custom CSS setting.
- The theme, the surface and the language are per browser, not per user, and there is no site-wide default an
  administrator can set.
- The console's name and the sign-in headline are the only branding settings (*Settings → General*); there is no
  logo upload.
- Two languages. A third needs its dictionary under `frontend/src/locales/` and its entry in
  `frontend/src/i18n.js`.
