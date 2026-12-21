---
title: Radio View
description: The Radio view, its Add station, Edit station and Import dialogs, and Browse, which finds stations on radio-browser.info
weight: 4
---

`6` opens the Radio view, a list of your [internet radio stations](../../../sources/radio/): your [favorite](../../playback/favorites/) stations first, each marked with a `*` where the `▶` of the station playing shows, and then the others, each group by name. The panel's title counts them, such as `9 stations`, and a list with none reads `No stations yet`.

The columns are **Station**, **Genre**, **Codec**, **kbps**, **Ctry** and **Decoder**. The Decoder column tells you how the station plays:

| Decoder          | Means                                                   |
|------------------|---------------------------------------------------------|
| `✓ native`       | MP3, Ogg Vorbis, FLAC or WAV, which gofi decodes itself |
| `▸ ffmpeg`       | AAC, MP4, Opus or WebM, which play through ffmpeg       |
| `× needs ffmpeg` | The same, with ffmpeg not installed                     |

The codec, the bitrate and the Decoder column are blank until the station has played once, unless they came from radio-browser.info.

While a station plays, the view shows **NOW STREAMING** below the list, with the song the station names, the station, its format, and how long ago the title changed, such as `title updated 1:12 ago`.

## Keys

| Key      | Does                                                                        |
|----------|-----------------------------------------------------------------------------|
| `enter`  | Plays the station, replacing the queue                                      |
| `a`      | Adds the station to the queue                                               |
| `n`      | Opens [Add station](#adding-a-station)                                      |
| `e`      | Opens [Edit station](#editing-and-removing) on the station under the cursor |
| `i`      | Opens [Import M3U/PLS](#importing-a-playlist)                               |
| `b`      | Opens [Browse](#browse)                                                     |
| `*`      | Marks the station as a favorite, or unmarks it, which moves it in the list  |
| `ctrl+r` | Reloads the station list                                                    |

The list keys move the cursor, which stays on its station as `*` moves it. In the Radio view, `n` opens Add station rather than skipping to the next track, and `ctrl+r` reloads the stations rather than the source. A station goes in no playlist, so `P` there adds nothing, and says so.

The panel's top border has the same actions as buttons: **+ Add station**, **Import M3U/PLS** and **Browse ›**. When the panel is too narrow for all three, the last ones drop out first.

## Adding a Station

`n`, or **+ Add station**, opens **Add station**, the dialog that **+ Radio** on the first run's Welcome screen opens too:

| Field               | Takes                                                          |
|---------------------|----------------------------------------------------------------|
| Name                | 1 to 100 characters, not taken by another station              |
| Stream URL          | The stream's address, starting `http://` or `https://`         |
| Genre (optional)    | Up to 100 characters                                           |
| Country (optional)  | A two-letter code, such as `US`, in either case                |
| Logo URL (optional) | A link to the station's logo, starting `http://` or `https://` |

`enter` in the Name field moves on to the Stream URL, and `enter` in a later field, or **Add station**, adds the station. gofi saves it without contacting it, as [`gofi radio add`](../../../sources/radio/#adding-stations) does. The status line reads `Adding…`, then the dialog closes and the station shows in the list. A missing field reads `Enter the station name` or `Enter the stream URL`, and a value gofi refuses, such as a name another station has, leaves the dialog open with the reason in the status line.

## Editing and Removing

`e` opens **Edit station** on the station under the cursor, with its fields filled in. **Save** keeps the changes. A station whose stream URL you change forgets what its old stream reported, its codec, bitrate and description, and the radio-browser.info ID it came with. Its plays no longer [count on radio-browser.info](../../../sources/radio/#what-radio-browserinfo-sees). Its homepage stays. The Logo URL sets the logo the player shows while the stream gives no art, and emptying it clears the logo.

**Remove**, at the left of the dialog's buttons, asks first: **Remove** and the station's name, with its stream URL. `y` or `enter` removes it, and `n` or `esc` keeps it. Removing a station leaves the queue as it is. The Radio view has no key of its own for removing.

## Importing a Playlist

`i`, or **Import M3U/PLS**, opens **Import M3U/PLS**, which adds stations from an M3U or PLS playlist file:

1. Type or paste the file's path in **File** and press `enter`. The path can start with `~`, and a relative one starts in the directory gofi was started from.
2. The dialog lists the playlist's stations, each with a check box, its name and its stream URL, and the status line counts them, as in `12 stations · 3 already added`. The stations the Radio view lists already, by name or by stream URL, show dimmed and stay unchecked. Every other station starts checked.
3. Check the ones you want and press **Import**.

| Key                | In the station list                                                      |
|--------------------|--------------------------------------------------------------------------|
| `↑` `↓`, `j` `k`   | Move between the stations                                                |
| `space`            | Check or uncheck the station under the cursor                            |
| `a`                | Check every station not added yet, or uncheck them all once they all are |
| `enter`            | Import the checked stations                                              |
| `tab`, `shift+tab` | Move to the next or previous control                                     |
| `esc`              | Close the dialog                                                         |

A click on a station checks or unchecks it. The playlist is read as [`gofi radio import`](../../../sources/radio/#importing-a-playlist) reads it. A path without a file at it reads `File not found`, and Import with nothing checked reads `Check a station to import`. Once the stations are in, the dialog closes and a toast counts them, as in **Stations imported** with **9 stations added**. A station whose name is taken by then is left out.

## Browse

`b`, or **Browse ›**, shows Browse in the Radio view's place: a search of [radio-browser.info](../../../sources/radio/#finding-stations-on-radio-browserinfo), the community directory of internet radio. The breadcrumb reads `gofi › Radio › Browse`.

Browse opens on the directory's most popular stations. From the top down it has:

- **The search field**, `Search stations…`, which matches part of a station's name. The keys of the view, `enter play · a add to stations · * favorite · esc back`, sit at its right.
- **The filters**: `tag`, `country`, `language` and `codec`, each reading `any` until you pick one.
- **The stations**, with the columns **Station**, **Codec**, **kbps**, **Ctry**, **Tags** and **Votes**. A station that streams HLS reads `HLS` in the Codec column. The station that plays shows in the playing colour, and a station that is one of your favorite stations shows a `*` where the `▶` of the station playing shows.

The sort picker is in the panel's top border, the number of stations found in its title, such as `250 stations`, or `100+ stations` while more may follow, and the rows in view in its bottom border. More stations load as you scroll.

### Keys in Browse

| Key      | Does                                           |
|----------|------------------------------------------------|
| `enter`  | Plays the station, replacing the queue         |
| `a`      | Adds the station to your stations              |
| `*`      | Marks the station as a favorite, or unmarks it |
| `/`      | Moves the focus to the search field            |
| `f`      | Opens the tag picker                           |
| `ctrl+o` | Opens the sort picker                          |
| `ctrl+r` | Asks the directory again                       |
| `esc`    | Goes back to the Radio list                    |

The list keys move the cursor, and the playback keys keep working, `n` and the arrows too.

`a` adds the station to your stations, not to the queue, with what the directory knows of it, as [`gofi radio add --from-browser`](../../../sources/radio/#adding-a-station-from-the-directory) does. A toast reads **Added to stations** and the station's name, or **Already in stations** when a station has that name, or **Could not add station**. `enter` plays the station without adding it.

`*` marks the station as a [favorite](../../playback/favorites/). A station that is not one of your stations is added to them first, in one step, and the toast reads **Added to favorites** and its name. On one of your stations, `*` marks or unmarks it and keeps it in your stations. A station whose name another of your stations has reads **Already in stations**, as `a` does. `P` adds nothing in Browse.

Browse keeps its search, its filters and its stations when you go back to the list, and shows them again the next time it opens.

### The Search Field

While the search field has focus, it takes every key except `ctrl+c`, so `q`, `?` and the digits type into it. The search starts 300 milliseconds after you stop typing. `enter` starts it at once and moves the focus back to the stations. `esc`, `tab` and `↓` move the focus back too, and leave the search to start after its pause. A second `esc` then leaves Browse.

### Pickers

`f` opens the tag picker, a click opens any of them, and `←` and `→` move from one picker's menu to the next: tag, country, language, codec and sort, round again. `↑` `↓` move in the menu, `enter` takes the choice under the cursor, and `esc`, `f` or `ctrl+o` closes it. While a menu is open, `q` and `ctrl+c` quit and other keys wait.

| Picker   | Offers                                                                                      |
|----------|---------------------------------------------------------------------------------------------|
| tag      | `any`, then the directory's tags with the most working stations                             |
| country  | `any`, then the countries, which filter by their two-letter code                            |
| language | `any`, then the languages                                                                   |
| codec    | `any`, `MP3`, `AAC`, `AAC+`, `OGG` and `FLAC`                                               |
| sort     | **Popular**, most votes first, **Most clicked**, most started in the last day, and **Name** |

The tag, country and language lists load the first time their picker opens, and show `◐ loading…` meanwhile, or `× radio-browser.info offline` when the directory does not answer. Picking a new value starts a new search.

### States

| Row                                           | Means                                                |
|-----------------------------------------------|------------------------------------------------------|
| `◐ loading stations from radio-browser.info…` | The first stations are loading                       |
| Grey bars                                     | Rows that are still loading                          |
| `No stations found`                           | The search and the filters match no station          |
| `× radio-browser.info offline · ctrl+r`       | The directory did not answer. `ctrl+r` asks it again |

Browse asks the directory as it opens, as you search and as you scroll, and each station you play from it counts as a start there. [What radio-browser.info sees](../../../sources/radio/#what-radio-browserinfo-sees) has the details.

## The Mouse

A click selects a station, a double-click plays it, and the wheel moves through the list, in the Radio list and in Browse alike. In Browse, a click on the search field focuses it, a click on a picker opens its menu, a click in the menu chooses, and a click on `esc back` goes back to the list. In the dialogs, a click on a field focuses it and a click on a button presses it.
