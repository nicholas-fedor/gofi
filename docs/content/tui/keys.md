---
title: Keys
description: Every key the TUI binds, globally and in each view
weight: 7
---

gofi's keys are fixed. Keys are named as your terminal sends them: `A` is `shift+a`, and `J`, `K` and `S` are `shift+j`, `shift+k` and `shift+s`.

## Everywhere

These work in every view of the compact and full layouts. The playback keys also work in the [mini player](/tui/#mini).

| Key                  | Does                                                      |
|----------------------|-----------------------------------------------------------|
| `1` to `6`           | Artists, Albums, Tracks, Queue, Radio, Sources            |
| `/`                  | Search                                                    |
| `o`                  | Now playing view                                          |
| `,`                  | Settings                                                  |
| `?`                  | Help overlay                                              |
| `q`, `ctrl+c`        | Quit                                                      |
| `esc`                | Back, or dismiss the toasts first when any show           |
| `ctrl+r`             | Refresh the source, or the station list in the Radio view |
| `space`              | Play or pause                                             |
| `n`, `p`             | Next track, or restart the track or go back one           |
| `←`, `→`             | Seek 5 seconds back or forward                            |
| `shift+←`, `shift+→` | Seek 30 seconds back or forward                           |
| `+` or `=`, `-`      | Volume up or down 5%                                      |
| `m`                  | Mute, or restore the volume                               |
| `s`                  | Shuffle on or off                                         |
| `r`                  | Repeat off, all, one                                      |

> [!TIP]
> `ctrl+c` quits from anywhere. `q` types into a dialog's field or the search box instead, and does nothing while the help overlay shows.

## Lists

| Key              | Does              |
|------------------|-------------------|
| `↑` `↓`, `k` `j` | Move up or down   |
| `g` or `home`    | First row         |
| `G` or `end`     | Last row          |
| `pgup`, `pgdown` | Up or down a page |
| `enter`          | Open or play      |

## Library views

| Key      | View                            | Does                                                           |
|----------|---------------------------------|----------------------------------------------------------------|
| `ctrl+s` | Albums, Artists, Tracks         | Source menu                                                    |
| `[`, `]` | Albums, Artists, Tracks         | Previous or next source                                        |
| `ctrl+o` | Albums                          | Sort menu                                                      |
| `v`      | Albums                          | List or grid                                                   |
| `a`      | Albums, detail, Artists, Tracks | Add what the cursor is on to the queue                         |
| `A`      | Albums, detail, Artists, Tracks | Add the album, or all the artist's albums                      |
| `h`, `l` | Albums grid                     | Previous or next album, as `←` and `→` do in the grid          |
| `←`, `→` | Artists                         | Move between the Artists, Albums and Tracks columns            |
| `esc`    | Albums, detail, Artists         | Back to the albums, the previous column, or the search results |

[Library views](/tui/library/) says what `enter`, `a` and `A` do in each view.

## Queue view

| Key            | Does                                   |
|----------------|----------------------------------------|
| `enter`        | Play the entry                         |
| `x`            | Remove the entry                       |
| `J`, `shift+↓` | Move the entry down                    |
| `K`, `shift+↑` | Move the entry up                      |
| `c`            | Clear everything but the current entry |
| `S`            | Reshuffle what is up next              |

## Radio view

| Key      | Does                         |
|----------|------------------------------|
| `enter`  | Play the station             |
| `a`      | Add the station to the queue |
| `ctrl+r` | Reload the stations          |

In the Radio view, `n` does not skip to the next track.

## Sources view

| Key     | Does                                                        |
|---------|-------------------------------------------------------------|
| `n`     | Add a Navidrome or other Subsonic server                    |
| `enter` | Sign in again, or test the server                           |
| `t`     | Test the server                                             |
| `i`     | Put the source in searches of every source, or leave it out |
| `x`     | Remove the server, after you confirm with `y` or `enter`    |

In the Sources view, `n` does not skip to the next track, and `pgup` and `pgdown` jump to the first and last card.

## Search

| Key                 | Does                                                 |
|---------------------|------------------------------------------------------|
| `↓`, `tab`, `enter` | From the query to the results                        |
| `esc`, `/`          | From the results back to the query                   |
| `esc` in the query  | Close Search                                         |
| `tab`               | Next source's results                                |
| `→`, `←`            | One source's results, or every source again          |
| `[`, `]`            | Previous or next scope                               |
| `enter`             | Play the track or album, or open the artist's albums |
| `a`                 | Add the track or album to the queue                  |

While you type a query, every key goes into it, except `ctrl+c`.

## Settings

| Key              | Does                                          |
|------------------|-----------------------------------------------|
| `↑` `↓`, `j` `k` | Preview the previous or next theme            |
| `←` `→`, `h` `l` | Auto, Dark or Light, on the Appearance row    |
| `enter`          | Keep the theme and appearance                 |
| `esc`            | Put back the theme you had, or close Settings |
| `i`              | Import a theme                                |
| `,`              | Close Settings                                |

## Menus and dialogs

In the source and sort menus, `↑` `↓` or `k` `j` move, `enter` chooses, and `esc` closes. In a dialog, `tab` and `↓` move to the next control, `shift+tab` and `↑` to the one before, `enter` presses the control in focus or moves on from a field, and `esc` closes it. Fields take `←` `→`, `home` or `ctrl+a`, `end` or `ctrl+e`, `backspace`, `delete`, `ctrl+u` to clear up to the cursor, and paste.
