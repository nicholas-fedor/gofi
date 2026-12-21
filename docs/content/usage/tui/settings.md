---
title: Settings View
description: The Settings view's sections, their rows and keys, and the dialogs that add music folders and link ListenBrainz and Last.fm
weight: 7
---

`,` opens Settings over the main panel, and so does **⚙ Settings** at the bottom of the sidebar. The section list at the left holds **Playback**, **Library**, **Appearance**, **Sources**, **Scrobbling**, **Desktop**, **Advanced** and **Log**, and the section under its cursor shows at the right. The breadcrumb names it, as in `gofi › Settings › Library`.

Settings opens on Appearance with the theme list in focus. A change is written at once, as [`gofi config set`](../../settings/#from-the-shell) writes it, and a change made with `gofi config` in another terminal shows in the open section. Rows whose hint reads **Applies after a restart.** take effect at the next start.

## Keys

In the section list:

| Key                 | Does                                     |
|---------------------|------------------------------------------|
| `↑` `↓`, `j` `k`    | Show the section above or below          |
| `enter`, `→` or `l` | Move the focus to the section's controls |
| `esc`, `,`          | Close Settings                           |

In a section, the cursor stops on the rows you can change and skips the rest:

| Key              | Does                                                                       |
|------------------|----------------------------------------------------------------------------|
| `↑` `↓`, `j` `k` | Move between the rows                                                      |
| `←` `→`, `h` `l` | Take the choice beside, step a number, or move between a row's buttons     |
| `enter`          | Take the next choice, from the last back to the first, or press the button |
| `esc`            | Go back to the section list                                                |
| `,`              | Close Settings                                                             |

The rows come in a few kinds:

| Row     | Shows                                                           | Changes with                             |
|---------|-----------------------------------------------------------------|------------------------------------------|
| Choice  | Pills, such as **On** and **Off**, the chosen one in the accent | `←` `→`, or `enter` for the next         |
| Stepper | The value between `‹` and `›`                                   | `←` `→`, one step each                   |
| Buttons | One or more buttons                                             | `←` `→` to pick one, `enter` to press it |
| Text    | A value gofi reports, such as the output                        | Nothing. The cursor skips it             |

With the mouse, a click on a section opens it, a click on a pill chooses it, a click on `‹` or `›` steps, and a click on a button presses it. Appearance takes its own keys, which [Choosing a theme](../../themes/#choosing-a-theme) lists.

## Playback

| Row              | Setting                     | Takes                                                                       |
|------------------|-----------------------------|-----------------------------------------------------------------------------|
| Sample rate      | `audio.sample_rate`         | A menu of **Auto** and **44.1 kHz** to **192 kHz**. Applies after a restart |
| Output           |                             | The audio output in use, such as its backend, rate and format               |
| ReplayGain       | `audio.replaygain`          | **Off**, **Track**, **Album** or **Auto**                                   |
| Preamp           | `audio.replaygain_preamp`   | Steps of 0.5 dB, from −15 to +15 dB                                         |
| Prevent clipping | `audio.replaygain_clip`     | **On** or **Off**                                                           |
| Fallback gain    | `audio.replaygain_fallback` | Steps of 0.5 dB, from −15 to +15 dB                                         |
| Equalizer        | `audio.equalizer` and more  | **Edit…** opens the [Equalizer](../../playback/equalizer/#in-the-tui) dialog     |

[ReplayGain](../../playback/replaygain/) explains the modes, and [Sample rate](../../playback/output/#sample-rate) the rate.

## Library

`e` or **Edit** on the Local card in the [Sources view](../../../sources/#the-sources-view) opens this section. The **Music folders** row has two buttons. **Add folder…** opens the Add folder dialog, and **Rescan now** scans the folders, as [`gofi local scan`](../../../reference/cli-reference/local/scan/) does, with the Local card showing how far it has come.

Below it, each music folder has a row, which shows how gofi updates it while Watch for changes is on: `watching for changes`, `checking every 15 min` or `folder missing`, as on the [Local card](../../../sources/local/#updating-the-library). The row under the cursor shows **Remove**. A list with no folders reads `No music folders yet`.

| Row               | Setting                | Takes                          |
|-------------------|------------------------|--------------------------------|
| Watch for changes | `local.watch`          | **On** or **Off**              |
| Check every       | `local.poll_minutes`   | Steps of 1 min, from 1 to 1440 |
| Include in search | `search.local`         | **On** or **Off**              |
| Sort without      | `library.articles`     | **Default**, **None** or **Custom words…** |

**Sort without** sets the leading words names sort without. With The among them, The Beatles sort under B. **Default** is The, El, La, Los, Las, Le, Les, Os, As, O and A, and **None** sorts every name as it reads. **Custom words…** edits the words in the row's field, apart by spaces. A name with a sort tag sorts by the tag whatever the words. A change sorts every list again at once.

### Adding and Removing Folders

**Add folder** has one field, **Folder**. Type or paste a path, which can start with `~`, and press **Add** or `enter`. gofi adds it to `local.paths` once it finds a folder there, and the running gofi scans it. An empty field reads `Enter the folder`, and a path without a folder at it reads `Folder not found`.

**Remove** asks first, with **Remove** and the folder's path as the title, then `gofi stops scanning this folder.` and what happens to its tracks:

- `Its tracks leave the library.` while other music folders are left, since the rescan of the others drops them.
- `Its tracks stay in the library.` when it is the last folder, since no folder is left to rescan.

`y`, or `enter` on **Remove**, removes the folder. `n` or `esc` keeps it. `tab` and the arrows move between **Cancel** and **Remove**.

## Appearance

The theme list, the Auto, Dark and Light choice, and **New theme…**, **Import…** and **Export…**. The list shows up to nine themes and scrolls through the rest. [Themes](../../themes/#choosing-a-theme) covers them, and [Making a theme](../../themes/#making-a-theme) covers the theme editor that **New theme…**, `n` and `e` open.

## Sources

The section's title has an **Open Sources view** button, which closes Settings and opens the [Sources view](../../../sources/#the-sources-view). Below it, **In search** lists your sources with their kind and status, as their cards show them, and `in search` or `not in search` at the right. `←`, `→` and `enter` put the source in searches of every source or leave it out, as `i` on its card does. A note below the list reads `Add, edit, test, sign in and remove sources on the Sources view.`

## Scrobbling

| Row                | Shows or sets                                     |
|--------------------|---------------------------------------------------|
| ListenBrainz       | How the link stands, with **Link…** or **Unlink** |
| Send plays         | `scrobble.listenbrainz`, **On** or **Off**        |
| Last.fm            | The same for Last.fm                              |
| Send plays         | `scrobble.lastfm`, **On** or **Off**              |
| Music servers      | `scrobble.servers`, **On** or **Off**             |
| radio-browser.info | `radio.report_clicks`, **On** or **Off**          |

A linked service reads `✓ linked as <user> · 0 queued`, with **Unlink**. When the service refuses the sign-in, the row reads `▲ sign in again as <user> · 0 queued`, with **Link…**. A service that is not linked reads `not linked`, with **Link…**. The count is the plays that wait to be sent.

**radio-browser.info** sets whether gofi tells the directory of each play of a station from it, as [What radio-browser.info sees](../../../sources/radio/#what-radio-browserinfo-sees) explains. **Link…** opens the service's link dialog, and **Unlink** asks first. [Scrobbling from the TUI](../../scrobbling/#from-the-tui) walks through both dialogs and what they store. Before either opens, gofi checks that it has somewhere to keep the credentials, as [Without a keyring](../../../reference/security/#without-a-keyring) explains.

**Unlink ListenBrainz** or **Unlink Last.fm** shows the account and the plays it drops, such as `Drops 3 queued plays`, or reads `No plays are queued for it`. It takes the same keys as the dialog that removes a folder.

## Desktop

The section shows only the rows your system supports, as [What works where](../../desktop/#what-works-where) sets out. Linux shows them all. macOS shows **Close with q** and **Reopen where you left off**, since a terminal there can open the TUI of `gofi serve`, but it has none of the desktop integrations. Windows has neither, and the section reads **No desktop settings on this system.** The settings stay in `gofi config` either way.

| Row            | Shows or sets                                                                                                                                   |
|----------------|-------------------------------------------------------------------------------------------------------------------------------------------------|
| Track changes  | `notifications.enabled`, **On** or **Off**                                                                                                      |
| Tray icon      | `desktop.tray`, **On** or **Off**                                                                                                               |
| Start at login | `desktop.autostart`, **On** or **Off**                                                                                                          |
| Close with q   | `ui.q`: **Keep playing** closes the TUI while gofi plays on in the background, **Quit gofi** quits it. `Q` always quits gofi                    |
| Reopen where you left off | `ui.resume`, **On** or **Off**. On, the TUI of the background service opens as you left it                                |
| Terminal       | `desktop.terminal`, the terminal the tray icon and the widget open gofi in. `enter` or a click opens a menu of **System default**, named after the terminal it finds, the terminals gofi finds installed, and **Custom command…**, whose field takes a command of your own |
| Status         | The desktop as [`gofi doctor`](../../../reference/troubleshooting/#gofi-doctor) reports it: `✓` and what answers, `▲` and what is missing, or `×` and the failure |

The Status check and the list of terminals are read the first time the section shows. The Status check reads `◐ checking` meanwhile. While the Terminal menu is open, `↑` `↓` move, `enter` or a click chooses, and `esc` or a click outside it closes it. While you edit a custom command, the field takes every key but `ctrl+c`, `enter` saves it and `esc` puts it back.

## Advanced

| Row                        | Shows or sets                                                                                                                                                            |
|----------------------------|--------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| Mouse                      | `ui.mouse`, **On** or **Off**. Off leaves the mouse to the terminal. Applies after a restart                                                                             |
| Cover art                  | `ui.cover_art`, **Auto**, **Kitty**, **Sixel** or **Blocks**. Auto uses kitty graphics or sixel where the terminal has them, for covers and the shuffle and repeat icons |
| Motion                     | `ui.motion`, **On** or **Off**. Off shows every change at once, without animation, such as toasts sliding in and out                                                     |
| Secrets                    | Where credentials are kept, the OS keyring or the encrypted file, which `gofi auth init` and the No keyring available dialog set                                         |
| Welcome                    | **Show the welcome again**, which turns `ui.first_run` back on and opens the [Welcome screen](../../../getting-started/first-run/) in Settings' place                            |
| Data, Config, Cache, State | gofi's [directories](../../../reference/files/), with your home shortened to `~`                                                                                                           |
| Log level                  | The level gofi started with, which `--log-level`, `--debug` and `GOFI_LOG_LEVEL` set                                                                                     |

## Log

The Log section lists this run's log entries, newest first. It keeps the last 500 entries at `info` and above from the time gofi started, and adds new ones on top as they come. The pills at the top choose what it lists:

| Pill     | Lists                     |
|----------|---------------------------|
| Errors   | The errors                |
| Warnings | The warnings and errors   |
| All      | Every entry it keeps      |

`←` `→` move between the pills, and a click chooses one. `↑` `↓`, `j` `k` and the paging keys move the cursor, and a click puts it on an entry. Below the list, the entry under the cursor shows in full: its time, level and message, then its error, then its other values, such as the source. `L` anywhere in gofi opens this section on the entry of the newest error toast, and so does a click on an error toast. Debug entries and earlier runs are only in [the log file](../../../reference/files/#logs).
