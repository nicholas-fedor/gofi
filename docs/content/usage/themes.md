---
title: Themes
description: The built-in themes, the Terminal theme, making, importing and exporting themes, and the contrast policy
weight: 4
---

Every colour gofi draws comes from its theme's 20 semantic tokens. A theme recolours every view at once. gofi comes with 25 themes, including a Terminal theme that uses your terminal's own colours, imports Ghostty, base16, base24 and gofi themes, and has a theme editor for making your own.

## Choosing a Theme

In the TUI, press `,` for Settings, which opens on the Appearance section with the theme in use under the cursor:

- The movement keys (`↑` `↓`, `j` `k`, `g` `G`, `home` `end`, `pgup` `pgdown`) move through the themes and preview each one at once.
- `↓` past the last theme moves to the Auto, Dark and Light choice, where `←` and `→`, or `h` and `l`, pick one, and `↑` goes back to the list.
- `enter` keeps what you picked and leaves Settings open.
- `esc` puts back the theme you had when the preview differs from it, and goes back to the section list otherwise, where `esc` closes Settings. `,` closes it too.
- `i` opens the Import theme dialog.
- `n` opens the [theme editor](#making-a-theme) on a copy of the theme under the cursor, and `e` edits it. In Appearance these keys do not skip to the next track.
- With the mouse, a click previews a theme or a mode, and a double-click on a theme keeps it.

Picking the other variant of a family, such as gofi Light while the terminal is dark, also sets the appearance to match it. Choosing Dark or Light on a family theme moves the cursor to that family's variant.

The Welcome screen of the [first run](../../getting-started/first-run/) has a theme picker too.

From the command line, two settings choose the theme:

```bash
gofi config set ui.theme catppuccin
gofi config set ui.appearance auto
```

`ui.theme` names a family or one theme:

- **A family**, such as `gofi` or `catppuccin`, has a dark variant and, in most families, a light one. `ui.appearance` picks the variant: `dark`, `light`, or `auto` (the default), which asks the terminal for its background colour and follows it, or uses the dark variant when the terminal does not answer. gofi asks when it starts, and again when you choose Auto in Settings. A family without a light variant uses its dark one.
- **One theme**, such as `rose-pine-moon` or a theme you imported, is used whatever `ui.appearance` says.

A running gofi follows both settings as they change, including changes made with `gofi config set` from another terminal. While Settings is open, such a change waits until you close it, and `enter` there keeps your own pick instead. If `ui.theme` names no theme, gofi uses the gofi family and writes a warning to its [log](../../reference/files/#logs).

## Built-In Themes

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

Four more dark themes belong to no family, so you choose them by their ID: `catppuccin-macchiato`, `catppuccin-frappe`, `tokyo-night-storm` and `rose-pine-moon`. The family names `tokyo-night`, `nord` and `dracula` are also theme IDs. As a `ui.theme` value they name the family.

The built-in themes are generated from the colour tokens of gofi's TUI design. Where an upstream palette missed the [contrast policy](#contrast-policy), the theme's colours were adjusted to meet it.

This site is drawn in the gofi family too: gofi Light in light mode and gofi Dark in dark mode.

## The Terminal (ANSI) Theme

`terminal` draws with your terminal's own default foreground and background and its 16 ANSI colours, so gofi looks like the rest of your terminal and follows its colour scheme:

```bash
gofi config set ui.theme terminal
```

gofi cannot know those colours, so the contrast policy does not apply to this theme. Settings lists it third, after gofi Light, as Terminal (ANSI). Its tokens map to these colours:

```console
$ gofi theme export terminal
name = "Terminal (ANSI)"
appearance = "auto"

[colors]
bg = "default"
surface = "default"
surface-alt = "default"
border = "bright-black"
border-focus = "cyan"
text = "default"
text-muted = "default"
text-dim = "bright-black"
accent = "cyan"
accent-alt = "magenta"
accent-fg = "black"
selection-bg = "bright-black"
selection-fg = "bright-white"
playing = "magenta"
success = "green"
warning = "yellow"
error = "red"
progress-fill = "cyan"
progress-track = "bright-black"
art-placeholder = "bright-black"
```

## Tokens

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

## gofi Theme Files

A gofi theme is a TOML file with a name, an appearance, and a value for every token. `gofi theme export` writes any theme in this format, to a file or to standard output:

```console
$ gofi theme export gofi-dark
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

- `appearance` is `dark`, `light` or `auto`.
- `[colors]` must set the 20 tokens and no other key.
- A colour is `#RRGGBB`, one of the 16 ANSI colour names (`black`, `red`, `green`, `yellow`, `blue`, `magenta`, `cyan`, `white`, and each with a `bright-` prefix), or `default` for the terminal's own foreground or background.

A family name exports its dark variant. A second argument writes the theme to that file instead:

```bash
gofi theme export catppuccin-mocha
gofi theme export rose-pine-moon ~/rose.toml
```

## Making a Theme

The theme editor makes a theme from a copy of another, or changes one you made. In Settings › Appearance, press `n` or click **New theme…** to copy the theme under the cursor, named after it with ` copy`, as in **gofi Dark copy**. Press `e` to edit the theme under the cursor: a theme you made or imported opens as **Edit theme**, and saving writes over its file. A built-in theme opens as a copy, since gofi never overwrites the built-in themes.

The editor shows the theme's **Name**, **Dark** or **Light** (and **Auto** for a copy of an auto theme such as Terminal (ANSI)), and the 20 tokens in two columns, each with its swatch, its name and its colour. The token under the cursor shows below the list with a hex field and **R**, **G** and **B** steppers. The whole screen paints in the theme as you edit it.

| Key                | Does                                                                                    |
|--------------------|-----------------------------------------------------------------------------------------|
| `↑` `↓`            | Move between the tokens. `↓` from the tenth goes on to the eleventh                     |
| `←` `→`            | Switch columns in the list, or nudge the focused stepper by 1                           |
| `enter`            | Edit the colour of the token under the cursor in the hex field                          |
| `tab`, `shift+tab` | Move between Name, Dark/Light, the tokens, the hex field, the steppers, Cancel and Save |
| `ctrl+s`           | Save                                                                                    |
| `esc`              | Cancel                                                                                  |

The hex field takes `#RRGGBB`, an ANSI colour name such as `cyan` or `bright-black`, or `default`, as [theme files](#gofi-theme-files) do. A copy of an ANSI theme lists those names in place of hex values. The colour applies as soon as the field holds one.

The editor checks the [contrast policy](#contrast-policy) as you go: **✓ Readable**, or **× Hard to read** with the number of pairs below the policy and each pair, such as `accent on bg 1.8 < 4.5:1`. A token drawn in a failing pair shows `×` in the error colour. You can still save a theme that fails a pair.

**Save** writes the theme as gofi TOML to `$XDG_CONFIG_HOME/gofi/themes/<id>.toml`, where imported themes are kept, with the ID made from the name as an import makes it. A name or ID another theme or a family already has reads `× That name is taken`, and an empty name reads `× Enter the name`. The saved theme is put in use, the list scrolls to it, and a toast shows the file's name. **Cancel** puts back the theme you had. When anything changed, it asks first with **Discard changes**, which lists the colours changed: `y` or **Discard** drops the changes, and `n` or `esc` goes back to the editor.

The editor takes every key but `ctrl+c` while it is open, so `space`, the number keys and `ctrl+s` never reach the player or the views. It needs a window of at least 120×28. In a smaller one, `n`, `e` and **New theme…** show a toast that says so, and when you shrink the window while the editor is open, it hides with your changes and comes back when the window grows again.

## Importing a Theme

```bash
gofi theme import ~/.config/ghostty/themes/rose-pine-moon
gofi theme import tomorrow-night.yaml --keep-original
```

`gofi theme import` prints the theme's ID and any colours it adjusted, and leaves the current theme as it is:

```console
$ gofi theme import tomorrow-night.yaml
Imported Tomorrow Night as tomorrow-night (base16).
Adjusted 5 colours for contrast: text 6.6 → 7.0:1, text-muted 5.5 → 6.0:1, text-dim 3.8 → 4.5:1, error 4.4 → 4.5:1, selection-bg 1.4 → 1.5:1.
Pick it in Settings, or run gofi config set ui.theme tomorrow-night.
```

In the TUI, press `i` in Settings, or click **Import…**. Type or paste the file's path, and the dialog shows the theme's format, name, variant and swatches, and how readable it is: **✓ Readable**, with the number of colours it would adjust, or **× Hard to read**. **Import & apply** saves the theme with its adjusted colours and switches to it. **Keep original** saves and switches to it with the file's colours unchanged.

To export from the TUI, click **Export…** in Settings › Appearance. gofi writes the theme under the cursor as gofi TOML to `exported/<id>.toml` in its themes folder, `$XDG_CONFIG_HOME/gofi/themes/`, and a toast shows the file's name. Export has no key.

gofi tells the format from the file's content:

- **gofi TOML**, read as [gofi Theme Files](#gofi-theme-files) describes.
- **Ghostty**, read from its `background`, `foreground` and `palette = N=#RRGGBB` lines. Palette entries 0, 1, 2, 3, 5, 6, 8 and 15 must be set. Each token takes the colour the Terminal theme gives it, from this palette. `surface` and `surface-alt` are mixed a little from the background toward the foreground. The theme is dark when its background is darker than its foreground.
- **base16 and base24** YAML schemes, with the slots either at the top level or under `palette:`. base24's extra slots are not used.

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

A base16 scheme's `variant` sets its appearance. Without one, the scheme is dark when its background is darker than its text.

The theme keeps the name the file gives it, or a name made from the file name, as for a Ghostty file, which gives no name. Its ID is that name in lower case and without accents, with dashes for spaces and punctuation. A name or ID that is already taken by a built-in theme, a family, `terminal` or another imported theme gets the first free number, such as `rose-pine-moon-2`. Theme files can be at most 1 MiB.

Imported themes are saved as gofi TOML in `$XDG_CONFIG_HOME/gofi/themes/<id>.toml`. An import never overwrites a file there. Settings lists them after the built-in themes, by file name, with the ones imported while gofi runs at the end. Switch to a new theme in Settings, or with `gofi config set ui.theme <id>`. A gofi TOML file copied into that directory by hand is listed too, as it is, without the contrast adjustments.

## Contrast Policy

gofi measures contrast as the WCAG contrast ratio, and checks these pairs:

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

Every built-in theme meets the policy. Where an upstream palette failed it, its colours were adjusted the same way an import adjusts them. When you import a theme, gofi moves each colour that fails a minimum toward white or black by the least amount that meets its minimums. A colour lighter than the colour it is drawn on moves toward white, and a darker one toward black, unless only the other extreme meets the pair, as for `accent-fg` on a mid-tone `accent`. The backgrounds `bg`, `surface` and `surface-alt` never change. When `selection-fg` cannot reach 7:1 on `selection-bg`, the cursor row's background moves instead. A pair that cannot pass at all stays as close as it gets, and the import reports it.

`--keep-original` in the command, or **Keep original** in the dialog, saves the file's colours without these changes.
