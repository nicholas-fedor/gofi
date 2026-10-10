# Themes

Every colour gofi draws comes from its theme's 20 semantic tokens, so a theme recolours every view at once. gofi ships 25 themes, and imports Ghostty, base16, base24 and gofi themes.

## Choosing a theme

In the TUI, press `,` for Settings. In the Appearance section:

- The movement keys (`↑` `↓`, `j` `k`, `g` `G`, `home` `end`, `pgup` `pgdown`) move through the themes and preview each one at once.
- `↓` past the last theme reaches the Auto, Dark and Light choice, where `←` and `→`, or `h` and `l`, pick one, and `↑` goes back to the list.
- `enter` keeps the choice and leaves Settings open.
- `esc` goes back to the theme you had when the preview differs from it, and closes Settings otherwise.
- `i` opens the Import theme dialog.

Picking the other variant of a family also sets `ui.appearance` to match it.

The Welcome screen of the first run has a theme picker too.

From the command line, two settings choose the theme:

```bash
gofi config set ui.theme catppuccin
gofi config set ui.appearance auto
```

`ui.theme` names a family or a single theme:

- **A family**, such as `gofi` or `catppuccin`, has a dark and usually a light variant. `ui.appearance` picks the variant: `dark`, `light`, or `auto` (the default), which asks the terminal for its background colour and follows it, or uses the dark variant when the terminal does not answer. A family without a light variant uses its dark one.
- **A single theme**, such as `rose-pine-moon` or a theme you imported, is used whatever `ui.appearance` says.

A running gofi follows these settings as they change, including changes made with `gofi config set`, except while Settings is open. If `ui.theme` names no theme, gofi uses the gofi family and logs a warning.

## Built-in themes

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

The built-in themes are generated from `docs/design/tokens.json`, the colour tokens of the locked TUI design. Where an upstream palette missed the contrast policy below, the theme's colours were adjusted, and `tokens.json` records each change under the theme's `adjustments`.

## The Terminal (ANSI) theme

`terminal` draws with your terminal's own default foreground and background and its 16 ANSI colours, so gofi looks like the rest of your terminal and follows its colour scheme:

```bash
gofi config set ui.theme terminal
```

gofi cannot know those colours, so the contrast policy does not apply to this theme. It is listed third in Settings, after gofi Light.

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

## gofi theme files

A gofi theme is a TOML file with a name, an appearance, and a value for every token:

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
# ...and the other 14 tokens
```

- `appearance` is `dark`, `light` or `auto`.
- `[colors]` must set all 20 tokens, and nothing else.
- A colour is `#RRGGBB`, one of the 16 ANSI colour names (`black`, `red`, `green`, `yellow`, `blue`, `magenta`, `cyan`, `white`, and each with a `bright-` prefix), or `default` for the terminal's own foreground or background.

`gofi theme export` writes any theme in this format, to a file or to standard output. A family name exports its dark variant.

```bash
gofi theme export catppuccin-mocha
gofi theme export rose-pine-moon ~/rose.toml
```

## Importing a theme

```bash
gofi theme import ~/.config/ghostty/themes/rose-pine-moon
gofi theme import tomorrow-night.yaml --keep-original
```

In the TUI, press `i` in Settings, or choose **Import…**. The dialog shows the theme's format, name, variant and swatches, and how readable it is, before **Import & apply** keeps it and switches to it. **Keep original** keeps it and switches to it with the file's colours unchanged.

gofi tells the format from the file's content:

- **gofi TOML**, read as described above.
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

The theme keeps the name the file gives it, or a name made from the file name. Its ID is that name in lower case and without accents, with dashes for spaces and punctuation. A name or ID that is already taken by a built-in theme, a family, `terminal` or another imported theme gets the first free number, such as `rose-pine-moon-2`. Theme files can be at most 1 MiB.

Imported themes are saved as gofi TOML in `$XDG_CONFIG_HOME/gofi/themes/<id>.toml`, and Settings lists them after the built-in themes, by file name, with the ones imported while gofi runs at the end. `gofi theme import` prints the theme's ID and any colours it adjusted, and leaves the current theme as it is. Switch to the new theme in Settings, or with `gofi config set ui.theme <id>`. A gofi TOML file copied into that directory by hand is listed too, as it is, without the contrast adjustments.

## Contrast policy

gofi measures contrast as the WCAG contrast ratio, and checks these pairs:

| Token                                                            | Drawn on                       | Minimum |
|------------------------------------------------------------------|--------------------------------|---------|
| `text`                                                           | `bg`, `surface`, `surface-alt` | 7:1     |
| `text-muted`                                                     | `bg`, `surface`, `surface-alt` | 6:1     |
| `text-dim`                                                       | `bg`, `surface`, `surface-alt` | 4.5:1   |
| `accent`, `accent-alt`, `playing`, `success`, `warning`, `error` | `bg`                           | 4.5:1   |
| `selection-bg`                                                   | `bg`                           | 1.5:1   |
| `selection-fg`                                                   | `selection-bg`                 | 7:1     |
| `border-focus`, `progress-fill`                                  | `bg`                           | 3:1     |

Every built-in theme meets the policy. When you import a theme, gofi moves each colour that falls short toward white or black by the least amount that meets its minimums. The backgrounds `bg`, `surface` and `surface-alt` never change. When `selection-fg` cannot reach 7:1 on `selection-bg`, the cursor row's background moves instead. A pair that cannot pass at all stays as close as it gets, and the import reports it.

`--keep-original` in the command, or **Keep original** in the dialog, saves the file's colours without these changes.
