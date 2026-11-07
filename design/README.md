# gofi TUI design (v0.1, locked)

The source of truth is the Penpot file **tui**. This directory is a read-only snapshot of it: PNG exports of every locked board in `screens/`, the colour tokens in `tokens.json`, and in `desktop/` the boards of page **09 Desktop**: the tray icon, its menu and tooltip, and the Plasma widget. Those are drawn as Plasma draws them, in Breeze Dark for reference, outside the cell grid and the theme tokens, since the desktop's own theme colours them.

To change the design, change Penpot first, log it on the **99 Changelog** page, then re-export. Code follows the design, not the other way round.

## Cell grid

One terminal cell is 12×24 px (JetBrains Mono 20 px, 0.6 em advance, 24 px line height). Every board is a whole number of cells, so a board of `W×H` px is a terminal of `W/12 × H/24` cells. Box-drawing and block glyphs are drawn as vectors in Penpot. In the terminal they are plain Unicode characters. Cover art fills the same cells at the terminal's own pixel resolution, with kitty graphics in kitty and Ghostty and with sixel in Konsole, WezTerm and VS Code. Other terminals draw it as half-block `▀` pixels (two pixels per cell), as the boards show it.

Only solid colours from tokens are used. There is no opacity, gradient or shadow, and no emoji or Nerd Font glyphs (see `00-foundations-glyph-inventory.png`).

## Layout rules

- Feishin-style bordered panels:
  - The panel title and count sit in the top border, along with toolbars such as List/Grid, source and sort.
  - Position counters (`1-25 of 1,284`) sit in the bottom border.
  - The focused panel has a `border-focus` border.
- The sidebar shows Library entries with icons and per-source status. It has no key-hint row. `?` opens help.
- Breakpoints:

| Terminal size    | Layout                                       |
|------------------|----------------------------------------------|
| ≥ 180 cols, ≥ 28 | Full, plus an Up next panel                  |
| ≥ 120×28         | Full: sidebar, main panel, Now playing panel |
| ≥ 80×24          | Compact: tab strip, main panel, 3-row player |
| ≥ 30×5           | Mini player, bottom-anchored                 |
| < 30×5           | Terminal too small                           |

- Mini player rows have 2-column side margins and equal top and bottom padding. Info is always separated from the controls by a blank row or the progress bar.

| Rows | Content                                  |
|------|------------------------------------------|
| 5    | title · artist, blank, controls + time   |
| 6    | adds album row and progress bar          |
| 7    | adds a blank row before the progress bar |
| 8+   | queue fills the space above              |
| 12+  | adds the UP NEXT header                  |
| 14+  | adds the title bar                       |

  The "Now playing" divider label appears only at ≥ 80 cols.
- Copy is terse, with no explanatory blurbs and no em-dashes.

## Tokens

`tokens.json` is in [DTCG](https://design-tokens.github.io/community-group/format/) format:

- `brand`: the logo palette (`#61E0EE`, `#B7F8FF`, `#4FCBE0`, `#D6C295`, ink, paper).
- `themes.<id>.color.<token>`: one entry per built-in theme (24 in total).
- `themes.<id>.$extensions.gofi`:
  - `appearance` is `dark` or `light`.
  - `adjustments` lists every change made to the upstream palette to meet the contrast policy.

Built-in themes are generated from this file into `internal/ui/tui/foundations/theme/builtin/` by `task generate`. The Terminal (ANSI) theme exists only in code.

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

### Contrast policy

Each theme is checked against the backgrounds each token is drawn on:

| Pair                     | Minimum |
|--------------------------|---------|
| `text`                   | 7:1     |
| `text-muted`             | 6:1     |
| `text-dim`               | 4.5:1   |
| `accent-fg` on `accent`  | 4.5:1   |
| `selection-fg`           | 7:1     |
| Non-text (borders, bars) | 3:1     |

## Boards

File names are `<page>-<board>.png`:

| Prefix | Page                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
|--------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `00`   | Foundations: glyph inventory, layout spec                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `01`   | Tokens and themes: semantic reference, theme gallery, adjustments                                                                                                                                                                                                                                                                                                                                                                                              |
| `02`   | Components: player bar states, controls                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `03`   | Library at 120×36: albums (list, grid, source menu, sort menu, find, sidebar focus), album detail (with a two-disc album), artists, tracks, playlists (YouTube, Navidrome, gofi with a new playlist, the source menu, a track loading), playlist detail (favorites, recently played, a gofi playlist with rename and delete), favorites marked in tracks, albums, artists and an album detail, add to playlist, search (all sources, one source, with YouTube) |
| `03b`  | Playback at 120×36: queue, now playing, radio (add, edit, import, browse with loading and error and a station that would not play, favorites), the scrobble states and favorites toasts legends                                                                                                                                                                                                                                                                |
| `03c`  | System at 120×36: sources (with the add menu, and with a YouTube card), settings (playback with its sample rate menu, library, appearance, sources, scrobbling with its link dialogs and a refused sign-in, notifications, advanced), help, notifications, first run                                                                                                                                                                                           |
| `04`   | Compact 80×24: albums (source menu, sort menu, artist, loading, rows loading, load failed, page failed), playlists, search, mini player sizes with the 37×5 player loading, too small                                                                                                                                                                                                                                                                          |
| `05`   | Wide 200×50: albums, source menu                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `06`   | Flows: add Navidrome, link Plex, Jellyfin Quick Connect, keyring unavailable, import theme, add YouTube with its Google sign-in                                                                                                                                                                                                                                                                                                                                |
| `07`   | Keymap reference, mouse zones                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `99`   | Changelog                                                                                                                                                                                                                                                                                                                                                                                                                                                      |

The TUI golden tests run at 80×24, 120×36 and 200×50 and are compared against these boards.
