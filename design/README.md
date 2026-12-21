# gofi TUI Design (v0.1, Locked)

The source of truth is the Penpot file **tui**. This directory is a read-only snapshot of it: the colour tokens in `tokens.json`, and in `pages/` a PNG export of every locked board, with one folder per Penpot page. Each screen of the TUI has its own page, which has every size and state of that screen, and a board is named for its size and state alone. Page **09 Desktop** holds the tray icon, its menu and tooltip, and the Plasma widget. Those are drawn as Plasma draws them, in Breeze Dark for reference, outside the cell grid and the theme tokens, since the desktop's own theme colours them.

To change the design, change Penpot first, log it on the **99 Changelog** page, then re-export. Code follows the design.

## Cell Grid

One terminal cell is 12×24 px (JetBrains Mono 20 px, 0.6 em advance, 24 px line height). Every board is a whole number of cells, so a board of `W×H` px is a terminal of `W/12 × H/24` cells. Box-drawing and block glyphs are drawn as vectors in Penpot. In the terminal they are plain Unicode characters. Cover art fills the same cells at the terminal's own pixel resolution, with kitty graphics in kitty and Ghostty and with sixel in Konsole, WezTerm, and VS Code. Other terminals draw it as half-block `▀` pixels (two pixels per cell), as the boards show it.

A text input in focus shows the terminal's own cursor at its caret, a blinking bar in `accent` (in the terminal's own cursor colour under the Terminal theme). The boards draw it as a thin `cursor / accent` bar on the cell where typing goes, and the text frames read that cell as what lies under the cursor.

Only solid colours from tokens are used. The design uses no opacity, gradient, or shadow, and no emoji or Nerd Font glyphs (see `pages/00-foundations/glyph-inventory.png`).

## Layout Rules

- Feishin-style bordered panels:
  - The panel title and count sit in the top border, along with toolbars such as List/Grid, source, and sort.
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

| Rows | Content                                                                |
|------|------------------------------------------------------------------------|
| 5    | title · artist, blank, controls with the times                         |
| 6    | the times move to a progress row, and the controls end with the volume |
| 7    | adds a blank row before the progress row                               |
| 8+   | queue fills the space above                                            |
| 12+  | adds the UP NEXT header                                                |
| 14+  | adds the title bar                                                     |

  The "Now playing" divider label appears only at ≥ 80 cols.
- Copy is terse, without explanatory blurbs or em-dashes.

## Tokens

`tokens.json` is in [DTCG](https://design-tokens.github.io/community-group/format/) format:

- `brand`: the logo palette (`#61E0EE`, `#B7F8FF`, `#4FCBE0`, `#D6C295`, ink, paper).
- `themes.<id>.color.<token>`: one entry per built-in theme (24 in total).
- `themes.<id>.$extensions.gofi`:
  - `appearance` is `dark` or `light`.
  - `adjustments` lists every change made to the upstream palette to meet the contrast policy.

Built-in themes are generated from this file into `internal/tui/foundations/theme/builtin/` by `task generate`, which also writes the gofi Light and gofi Dark colours into the docs site's style sheets. The Terminal (ANSI) theme exists only in code.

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

Each theme is checked against the backgrounds each token is drawn on:

| Pair                                                                    | Minimum |
|-------------------------------------------------------------------------|---------|
| `text` on `bg`, `surface`, and `surface-alt`                            | 7:1     |
| `text-muted` on the same                                                | 6:1     |
| `text-dim` on the same                                                  | 4.5:1   |
| `accent`, `accent-alt`, `playing`, `success`, `warning`, `error` on `bg` | 4.5:1   |
| `accent-fg` on `accent`                                                 | 4.5:1   |
| `selection-fg` on `selection-bg`                                        | 7:1     |
| `selection-bg` on `bg`                                                  | 1.5:1   |
| `border-focus` and `progress-fill` on `bg`                              | 3:1     |

## Boards

Files are `pages/<page>/<board>.png`. The folder is the page's number and name, and the file is the board's name, such as `pages/10-albums/80x24-page-failed.png`. Page **08 Explorations** has explorations from before the lock and is not exported.

| Page               | Boards                                                                                                                                                                                                                                     |
|--------------------|--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| 00 Foundations     | Glyph inventory, layout spec                                                                                                                                                                                                               |
| 01 Tokens & Themes | Semantic token reference, theme gallery, adjustments                                                                                                                                                                                       |
| 02 Components      | Player bar states (playing, paused, live radio, idle, 80×24, muted, time left), the modes legend, controls with the hover, marquee, and unfold legends                                                                                                                                |
| 10 Albums          | List at 200×50, 120×36, and 80×24 (playing, a row under the pointer, a long title scrolling in the player, favorites, sidebar focus, source menu, sort menu, context menu, find, artist, loading, and failure states), the cover grid, album detail (add to playlist, favorites, a two-disc album), selected tracks in a detail, genre filter, decade filter |
| 11 Artists         | Artists, the sort menu, adding an artist, favorites, context menu                                                                                                                                                                          |
| 12 Tracks          | Tracks, favorites, the sort menu, the context menu of a track and of what plays, a track's details, selected tracks and their menu, a cut album unfolded under the pointer                                                                                                         |
| 13 Playlists       | Playlists at 120×36 (SoundCloud, Navidrome with read-only playlists, Plex with smart playlists, gofi with a new playlist, source and sort menus, context menu, a playlist loading) and 80×24 with its sort menu, playlist detail (favorites, recently played, rename and delete, context menu, a read-only playlist, a Navidrome playlist with its edit keys and the Add to playlist menu with its playlists) |
| 14 Search          | All sources, one source, with YouTube and SoundCloud, and 80×24                                                                                                                                                                            |
| 15 Queue           | Queue, an entry's context menu, the panel's own menu, selected entries                                                                                                                                                                     |
| 16 Now playing     | Now playing, its lyrics page, the scrobble states legend                                                                                                                                                                                   |
| 17 Radio           | Radio (favorites, add, edit, import, context menu, browse with loading, error, and context menu)                                                                                                                                           |
| 18 Sources         | Sources (the add menu, a card's context menu, YouTube and SoundCloud cards), the add and edit dialogs of each kind: Navidrome with an API key, SoundCloud, YouTube with its browser menu and Google code, Plex, Jellyfin Quick Connect     |
| 19 Settings        | Each section: playback with its sample rate menu and the Equalizer dialog, library with its Sort without menu and field, appearance with the theme dialogs and a theme's context menu, sources, scrobbling with its link dialogs and a refused sign-in, desktop per platform, advanced with its Motion toggle, the log, and theme import |
| 20 Mini player     | The mini player at each size, with the 37×5 player loading                                                                                                                                                                                 |
| 21 Overlays        | Help, notifications with a toast sliding in, first run, keyring unavailable, too small, and the favorites, artist add, theme, and failure toast legends                                                                                    |
| 07 Keymap & Mouse  | Keymap reference, mouse zones                                                                                                                                                                                                              |
| 09 Desktop         | Tray icon, tray menu and tooltip, the Plasma widget at each size                                                                                                                                                                           |
| 99 Changelog       | Changelog                                                                                                                                                                                                                                  |

The TUI golden tests run at 80×24, 120×36, and 200×50 and are compared against these boards.
