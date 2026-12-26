# Web POS Theme Presets Design

**Date:** 2026-12-26
**Status:** Approved in conversation
**Scope:** `apps/web` only

## Intent

Staff can personalise the POS they work on: pick a theme preset in "Cài đặt"
and the whole POS changes at once. Developers can add a preset by supplying
tokens, without touching any screen.

## Goals

- A "Bộ giao diện" choice in the "Giao diện" section ("Máy này"), above
  "Chế độ màu". It applies immediately, without a reload, and is remembered.
- Preset and colour mode are independent: every preset has light and dark.
- A preset may change colours, radius, shadows and fonts.
- Adding a preset takes one CSS file with a standard shadcn token block (only
  its two selectors change) plus one entry in the preset list.
- Two presets ship: **The MAY** (default, looks as it does today) and
  **Indigo** (square corners, from the shadcn block the user supplied).
  Both use Be Vietnam Pro.

## Non-goals

- Store-wide or per-account presets, and any server change.
- Editing colours in the UI.
- Changing layout or the shadcn component style (Maia stays; Sera is not adopted).

## Constraints

- Preferences belong to the terminal, not the signed-in staff member. Staff who
  share a terminal share its preset, as with the colour mode today.
- QR codes and the print palette stay fixed in every preset.
- Text and background pairs keep reaching WCAG 4.5:1 in every preset and mode.

## Approaches

1. **CSS file per preset, selected by an attribute on `<html>`, stored per
   device (picked).** Web-only, no runtime token code, fits the existing
   semantic tokens. All presets ship in the bundle, which is small.
2. **Preset stored on the server for the whole store.** Consistent across
   terminals, but needs storage, permissions and sync, and works against
   personalisation. The user chose per device.

## Design

- **Preset files:** `src/themes/<id>.css` holds `:root[data-preset="<id>"]` and
  `.dark[data-preset="<id>"]`. The MAY's current values move into such a file.
- **Base tokens:** `index.css` keeps the Tailwind mapping and shared defaults
  for what a shadcn block lacks. `primary-hover`, `primary-soft` and `brand`
  derive from the preset's own colours; success, warning, info, destructive
  companions and scrim have neutral light and dark defaults. A preset may
  override any of them, so none falls back to The MAY's browns.
- **Selection:** the preset id lives in the existing preferences store
  (`pos_preferences`). It is applied to `<html>` before the first render, so
  there is no flash. A missing or unknown id falls back to The MAY.
- **Settings:** the choices come from the preset list, each with its name and a
  colour swatch, and keep the 48px touch target.

### One-time cleanup

- `rounded-4xl` and bare `rounded` follow `--radius`. The MAY must keep its
  current look, including pill buttons, so the 4xl radius is a token that a
  preset can set. `rounded-full` stays round.
- Tailwind's default shadow scale maps to tokens that presets can override.
- Fonts map to tokens in the same way.

### Tests

- The contrast test runs over every listed preset in both modes, on resolved
  values: hex, `oklch`, alpha and derived colours. It fails with the preset,
  mode and pair named.
- Every listed preset has a CSS file with both blocks, and every file is listed.
- Selecting, persisting and falling back from an unknown id are covered.
- The Indigo dark `primary` as supplied reaches only about 2:1 on the
  background, so it is lightened, with a dark `primary-foreground`. Its light
  `muted-foreground` on `muted` (about 4.3:1) is darkened slightly.

## Left to the builder

Exact derived mixes, Indigo's adjusted values, and how the test resolves colours.
