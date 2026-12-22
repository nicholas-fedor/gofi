# gofi TUI Design

This directory is a read-only export of the Penpot file **tui**. The code follows it.

| Path          | Contains                                            |
|---------------|-----------------------------------------------------|
| `pages/`      | A PNG of every board, in one folder per Penpot page |
| `tokens.json` | The colors of every built-in theme                  |

Each screen has its own page. A board is named for its size and state, such as `pages/10-albums/80x24-page-failed.png`.

## Changing the Design

1. Change the board in Penpot.
2. Log the change on the **99 Changelog** page.
3. Export the boards and the tokens again.
4. Change the code.

## Cell Grid

- One terminal cell is 12×24 px.
- The font is JetBrains Mono at 20 px.
- Every board is a whole number of cells.
- Every color is a solid color from the tokens, without opacity, gradients, or shadows.
- `pages/00-foundations/glyph-inventory.png` shows every glyph the TUI uses. Emoji and Nerd Font glyphs are not allowed.
- The boards show cover art as half blocks. Terminals with a graphics protocol draw it at full resolution.
- The boards show the note of an album without a cover at full resolution. Other terminals draw it as half blocks.
- A focused text input shows the terminal's cursor as a blinking bar in `accent`. The Terminal theme uses the terminal's own cursor color.

The boards on page **09 Desktop** follow Plasma's Breeze Dark theme instead of the grid and the tokens.

## Layout

| Terminal size | Layout                                                 |
|---------------|--------------------------------------------------------|
| ≥ 180×28      | Full with an Up next panel                             |
| ≥ 120×28      | Full with a sidebar, main panel, and Now playing panel |
| ≥ 80×24       | Compact with a tab strip, main panel, and 3-row player |
| ≥ 30×5        | Mini player at the bottom of the terminal              |
| < 30×5        | Terminal too small                                     |

- A panel's title, count, and toolbar are in its top border.
- A panel's position counter is in its bottom border.
- The focused panel has a `border-focus` border.
- The sidebar shows no key hints.
- Copy is short and has no em dashes.

### Mini Player

| Rows | Content                                                               |
|------|-----------------------------------------------------------------------|
| 5    | Title and artist, a blank row, and the controls with the times        |
| 6    | The times move to a progress row and the controls end with the volume |
| 7    | Adds a blank row before the progress row                              |
| 8    | The queue fills the space above                                       |
| 12   | Adds the Up next header                                               |
| 14   | Adds the title bar                                                    |

- Rows have a 2-column margin on each side.
- The padding above and below is equal.
- The "Now playing" label appears at 80 columns or more.

## Tokens

`tokens.json` uses the [DTCG](https://design-tokens.github.io/community-group/format/) format.

| Key                                        | Contains                                                |
|--------------------------------------------|---------------------------------------------------------|
| `brand`                                    | The logo's colors                                       |
| `themes.<id>.color.<token>`                | A theme's colors                                        |
| `themes.<id>.$extensions.gofi.appearance`  | `dark` or `light`                                       |
| `themes.<id>.$extensions.gofi.adjustments` | Each upstream color changed to meet the contrast policy |

`task generate` builds the themes in `internal/tui/foundations/theme/builtin/` and the documentation site's colors from this file. The Terminal theme exists only in code.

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

### Contrast Policy

| Pair                                                                         | Minimum |
|------------------------------------------------------------------------------|---------|
| `text` on `bg`, `surface`, and `surface-alt`                                 | 7:1     |
| `text-muted` on the same                                                     | 6:1     |
| `text-dim` on the same                                                       | 4.5:1   |
| `accent`, `accent-alt`, `playing`, `success`, `warning`, and `error` on `bg` | 4.5:1   |
| `accent-fg` on `accent`                                                      | 4.5:1   |
| `selection-fg` on `selection-bg`                                             | 7:1     |
| `selection-bg` on `bg`                                                       | 1.5:1   |
| `border-focus` and `progress-fill` on `bg`                                   | 3:1     |
