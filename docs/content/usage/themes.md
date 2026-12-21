---
title: Themes
description: Choose, import, or make a theme
weight: 33
---

## Choosing a Theme

{{< tabs >}}
{{< tab name="TUI" >}}

1. Press `,` for Settings. It opens on the theme list.
2. Move through the list to preview each theme.
3. Press `enter` to keep one.

**Auto**, **Dark**, and **Light** below the list pick the variant. **Auto** follows your terminal's background.

{{< /tab >}}
{{< tab name="Shell" >}}

```bash
gofi config set ui.theme catppuccin
gofi config set ui.appearance dark
```

{{< /tab >}}
{{< /tabs >}}

## Built-In Themes

Set `ui.theme` to a family or to the ID of one theme. With a family, `ui.appearance` picks the dark or light variant.

| Family      | `ui.theme`    | Dark variant                | Light variant              |
|-------------|---------------|-----------------------------|----------------------------|
| gofi        | `gofi`        | gofi Dark (`gofi-dark`)     | gofi Light (`gofi-light`)  |
| Catppuccin  | `catppuccin`  | Mocha (`catppuccin-mocha`)  | Latte (`catppuccin-latte`) |
| Tokyo Night | `tokyo-night` | Tokyo Night (`tokyo-night`) | Day (`tokyo-night-day`)    |
| Gruvbox     | `gruvbox`     | Dark (`gruvbox-dark`)       | Light (`gruvbox-light`)    |
| Nord        | `nord`        | Nord (`nord`)               | None                       |
| Dracula     | `dracula`     | Dracula (`dracula`)         | None                       |
| Rosé Pine   | `rose-pine`   | Rosé Pine (`rose-pine`)     | Dawn (`rose-pine-dawn`)    |
| Everforest  | `everforest`  | Dark (`everforest-dark`)    | Light (`everforest-light`) |
| Kanagawa    | `kanagawa`    | Wave (`kanagawa-wave`)      | Lotus (`kanagawa-lotus`)   |
| Solarized   | `solarized`   | Dark (`solarized-dark`)     | Light (`solarized-light`)  |
| One         | `one`         | One Dark (`one-dark`)       | One Light (`one-light`)    |

These dark themes have no family:

- `catppuccin-macchiato`
- `catppuccin-frappe`
- `tokyo-night-storm`
- `rose-pine-moon`

The `terminal` theme uses your terminal's own colours. It shows no cover art.

## Importing a Theme

gofi imports Ghostty, base16, base24, and gofi themes.

{{< tabs >}}
{{< tab name="TUI" >}}

1. Press `,` for Settings.
2. Press `i`.
3. Enter the path of the theme file.
4. Choose **Import & apply**. Choose **Keep original** to leave its colours unchanged.

{{< /tab >}}
{{< tab name="Shell" >}}

```bash
gofi theme import ~/.config/ghostty/themes/rose-pine-moon
```

The command prints the theme's ID. Set it as `ui.theme` to use the theme. `--keep-original` leaves its colours unchanged.

{{< /tab >}}
{{< /tabs >}}

An import adjusts colours that would be hard to read. See [Contrast Policy](#contrast-policy).

## Making a Theme

1. Press `,` for Settings and move to a theme.
2. Press `n` to copy it or `e` to edit it.
3. Change its colours. The whole screen shows the result.
4. Press `ctrl+s` to save.

The editor needs a window of at least 120×28. It warns you about colours that are hard to read.

| Key      | Does                              |
|----------|-----------------------------------|
| `↑`, `↓` | Choose a colour                   |
| `enter`  | Type its value                    |
| `←`, `→` | Switch columns or change a slider |
| `tab`    | Move to the next control          |
| `ctrl+s` | Save                              |
| `esc`    | Cancel                            |

Themes you make or import are saved in `~/.config/gofi/themes/` on Linux. [Files and Paths](../files/) lists the other systems.

## Theme File Format

A theme is a TOML file that sets every colour. `gofi theme export` writes any theme in this format.

```bash
gofi theme export gofi-dark my-theme.toml
```

```toml
name = "gofi Dark"
appearance = "dark"

[colors]
bg = "#0E1416"
surface = "#141C1F"
surface-alt = "#1E2A2F"
border = "#2A3A40"
border-focus = "#61E0EE"
text = "#E6F3F5"
text-muted = "#A9BFC4"
text-dim = "#7D949A"
accent = "#61E0EE"
accent-alt = "#D6C295"
accent-fg = "#0E1416"
selection-bg = "#1F4A53"
selection-fg = "#D8FBFF"
playing = "#D6C295"
success = "#7BD88F"
warning = "#E5C07B"
error = "#F2868C"
progress-fill = "#61E0EE"
progress-track = "#33464D"
art-placeholder = "#1A2529"
```

`appearance` is `dark`, `light`, or `auto`. A colour is one of these:

- A hex value such as `#61E0EE`.
- An ANSI colour name such as `cyan` or `bright-black`.
- `default` for the terminal's own foreground or background.

| Token             | Used for                                                    |
|-------------------|-------------------------------------------------------------|
| `bg`              | Terminal background                                         |
| `surface`         | Panel background                                            |
| `surface-alt`     | Alternate rows, input fields, Now playing panel             |
| `border`          | Unfocused panel borders, dividers                           |
| `border-focus`    | Focused panel border, focused control outline               |
| `text`            | Primary text                                                |
| `text-muted`      | Secondary text (artist, album, counts)                      |
| `text-dim`        | Tertiary text (placeholders, disabled)                      |
| `accent`          | Active nav item, links, primary highlights                  |
| `accent-alt`      | Secondary highlight                                         |
| `accent-fg`       | Text drawn on an `accent` background                        |
| `selection-bg`    | Cursor row background                                       |
| `selection-fg`    | Cursor row text                                             |
| `playing`         | Playing indicator and playing row text                      |
| `success`         | Connected status, success toasts                            |
| `warning`         | Needs-auth status, warning toasts                           |
| `error`           | Error status, error toasts                                  |
| `progress-fill`   | Played part of progress and volume bars                     |
| `progress-track`  | Unplayed part of progress and volume bars                   |
| `art-placeholder` | Cover art cell before the image loads or when there is none |

### Scheme Slots

| Slot     | Tokens                                          |
|----------|-------------------------------------------------|
| `base00` | `bg`, `accent-fg`                               |
| `base01` | `surface`, `art-placeholder`                    |
| `base02` | `surface-alt`, `selection-bg`, `progress-track` |
| `base03` | `border`, `text-dim`                            |
| `base04` | `text-muted`                                    |
| `base05` | `text`                                          |
| `base06` | `selection-fg`                                  |
| `base08` | `error`                                         |
| `base0A` | `warning`                                       |
| `base0B` | `success`                                       |
| `base0D` | `accent`, `border-focus`, `progress-fill`       |
| `base0E` | `accent-alt`, `playing`                         |

## Contrast Policy

Built-in themes meet these WCAG contrast ratios. An import moves each colour that misses its ratio toward white or black until it meets the ratio.

| Token                                                            | Drawn on                       | Minimum |
|------------------------------------------------------------------|--------------------------------|---------|
| `text`                                                           | `bg`, `surface`, `surface-alt` | 7:1     |
| `text-muted`                                                     | `bg`, `surface`, `surface-alt` | 6:1     |
| `text-dim`                                                       | `bg`, `surface`, `surface-alt` | 4.5:1   |
| `accent`, `accent-alt`, `playing`, `success`, `warning`, `error` | `bg`                           | 4.5:1   |
| `accent-fg`                                                      | `accent`                       | 4.5:1   |
| `selection-bg`                                                   | `bg`                           | 1.5:1   |
| `selection-fg`                                                   | `selection-bg`                 | 7:1     |
| `border-focus`, `progress-fill`                                  | `bg`                           | 3:1     |
