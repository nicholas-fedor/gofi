---
title: Desktop Integration
description: The background service, the tray icon, the Plasma widget, MPRIS media controls, playerctl and desktop notifications on Linux
weight: 6
---

On Linux, the running gofi joins your desktop session: it is an MPRIS player, so media keys, desktop widgets and `playerctl` control it, and it shows a notification when the track changes. Both need a D-Bus session bus, which every Linux desktop runs. macOS and Windows have neither, and gofi plays on without them.

Both run while gofi does, with the TUI or as the [background service](#background-service). `gofi doctor` checks them, as [Troubleshooting](../../reference/troubleshooting/#gofi-doctor) explains.

## What Works Where

Most of this page follows freedesktop standards, so it works on any Linux desktop. Starting the service, at login or from the desktop, goes through systemd, and the widget is KDE Plasma's alone.

| Feature                                                                       | Where it works                                                                                                                                                                     |
|-------------------------------------------------------------------------------|------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| [Media controls](#media-controls-mpris) and [notifications](#notifications)   | Linux, on any desktop with a session bus                                                                                                                                           |
| [Tray icon](#tray-icon)                                                       | Linux, on a desktop whose tray shows StatusNotifierItems: KDE Plasma, Xfce, Cinnamon, MATE, LXQt, Budgie, or waybar. GNOME needs the AppIndicator extension, which Ubuntu turns on |
| [`gofi serve`](#background-service)                                           | Linux, macOS and Windows                                                                                                                                                           |
| [Opening the TUI](#opening-the-tui) on `gofi serve`                           | Linux and macOS. On Windows the gofi commands control `gofi serve`, and `gofi` reports that it runs already                                                                        |
| The systemd user service, **Start at login**, and `gofi` starting the service | Linux with systemd                                                                                                                                                                 |
| **Open gofi** from the tray, the widget and the media controls                | Linux with systemd, which runs the terminal                                                                                                                                        |
| [Plasma widget](#plasma-widget)                                               | KDE Plasma 6                                                                                                                                                                       |

On Linux without systemd, such as Alpine, Void or Artix, run `gofi serve` yourself, such as from your desktop's autostart, and the tray icon, media controls, notifications and widget work as on any other system.

## Background Service

`gofi serve` runs gofi without the TUI. Playback, the media controls, notifications, scrobbling and the [remote control commands](../remote-control/) keep working with no terminal open. On Linux with systemd, the gofi packages and `task install` also install a systemd user unit that runs it:

```bash
systemctl --user start gofi     # start it now
systemctl --user stop gofi      # stop it
journalctl --user -u gofi       # what it printed
```

On every system, `gofi quit` stops the service from any terminal, as **Quit gofi** in the tray and `Q` in its TUI do.

To start it with your desktop session, turn on **Start at login** in Settings › Desktop, or run `gofi config set desktop.autostart true`. The running gofi then enables the unit through systemd, as `systemctl --user enable gofi` would, and disables it again when you turn the setting off. While the setting is on, each start of gofi makes sure the unit is enabled. While it is off, gofi leaves the unit as `systemctl` left it, until you turn the setting on and off again.

gofi still writes its own [log](../../reference/files/#logs). The service runs with the environment of your systemd user session, which KDE Plasma and GNOME fill from the desktop session, so ffmpeg and yt-dlp must be on that `PATH`.

The unit runs gofi in a sandbox. It sees your home folder and the rest of the system read-only, and writes only its own folders, the yt-dlp and Deno caches, and `/tmp`. Its own folders are the default ones under `~/.local/share`, `~/.config`, `~/.cache` and `~/.local/state`. If you moved gofi's data or state folder with `XDG_DATA_HOME` or `XDG_STATE_HOME`, add it in a drop-in, which `systemctl --user edit gofi` opens:

```ini
[Service]
ReadWritePaths=/path/to/data/gofi /path/to/state/gofi
```

systemd builds this sandbox for a user service in a user namespace, so it needs unprivileged user namespaces, which some systems turn off, such as with the `kernel.unprivileged_userns_clone=0` sysctl. There the service fails to start, and `journalctl --user -u gofi` says why. To run it without the sandbox's file system and kernel protections, add this drop-in with `systemctl --user edit gofi`. The rest of the hardening, such as the system call filter, stays:

```ini
[Service]
ProtectSystem=no
ProtectHome=no
ReadWritePaths=
ProtectKernelTunables=no
ProtectKernelModules=no
ProtectKernelLogs=no
ProtectClock=no
ProtectHostname=no
```

### Opening the TUI

On Linux and macOS, `gofi` opens the TUI on the service when the service runs, and on Linux it starts the service first when it is installed and stopped. The TUI then runs inside the service, on your terminal, as if gofi had started there. `q` closes it and the music plays on, and `Q` or `ctrl+c` quit gofi and stop the service, as [Closing and quitting](../tui/keys/#closing-and-quitting) explains.

The TUI shows on one terminal at a time. Running `gofi` in a second terminal moves it there, and the first prints `gofi: open gofi: gofi opened in another terminal`. The TUI opens as you left it: the same view, cursor, open album and search, on whichever terminal opens it, while covers are drawn again for that terminal. Changes made while it was closed, such as a scan or a playlist edited with `gofi playlist`, show as it opens. To open it afresh each time instead, turn off **Reopen where you left off** in Settings › Desktop, or run `gofi config set ui.resume false`.

From the desktop, the [tray icon](#tray-icon) and the media controls' Raise open the TUI in a terminal of its own:

- **By default** gofi uses your preferred terminal, as the freedesktop [Default Terminal Execution Specification](https://github.com/Vladimir-csp/xdg-terminal-exec) has it: the first installed terminal an `xdg-terminals.list` file names, such as `~/.config/xdg-terminals.list` or your desktop's own, like `ubuntu-xdg-terminals.list`. gofi reads these files itself, so `xdg-terminal-exec` need not be installed.
- **Without a preference,** gofi picks an installed terminal that belongs to your desktop, such as Konsole on KDE Plasma or Console on GNOME, then any other.
- **Settings › Desktop › Terminal** picks one of the terminals gofi found instead, or a command of your own, such as `foot --app-id gofi`, after which gofi adds itself. `desktop.terminal` holds the choice: empty for your default, a desktop entry such as `kitty.desktop`, or the command.

The terminal runs as a systemd user unit of its own, and where it can, its window is titled gofi with gofi's app ID, so it groups under gofi's icon. `task install` also adds gofi to your app launcher, which opens it in your desktop's own terminal.

Only the terminal and the variables that say what it draws, such as `TERM`, `COLORTERM` and `KITTY_WINDOW_ID`, pass to the service. With `--data-dir` or `GOFI_DATA_DIR`, `gofi` opens the TUI of a service already running on that directory, and never starts one.

## Tray Icon

While the background service runs, gofi shows its icon in the system tray, as a StatusNotifierItem. KDE Plasma, Xfce, Cinnamon, MATE, LXQt, Budgie and waybar show it. GNOME shows it with the [AppIndicator extension](https://extensions.gnome.org/extension/615/appindicator-support/), which Ubuntu turns on.

- **A click** opens the TUI in your terminal, as [Opening the TUI](#opening-the-tui) explains.
- **A middle click** plays or pauses.
- **The wheel** turns the volume up or down by 1% a notch.
- **Its tooltip** shows what plays, its artist and album, and Paused while paused.

A right click opens its menu: what plays, **Pause** or **Play**, **Previous**, **Next**, **Shuffle**, the **Repeat** submenu with **Off**, **All** and **One**, then **Open gofi** and **Quit gofi**, which stops the service. With nothing queued, the menu reads **Nothing playing** and the playback items are off.

To hide the icon, turn off **Tray icon** in Settings › Desktop, or run `gofi config set desktop.tray false`. The icon is gofi's own, which `task install` puts in your icon theme. A gofi that runs its own TUI shows no tray icon.

## Plasma Widget

On KDE Plasma 6, gofi has a widget for the panel and the desktop, which the `gofi-plasma-widget` package and `task install` install. Other desktops have no use for it. Add it as any other: right-click the panel or the desktop, choose **Add Widgets…**, and pick **gofi**.

In the panel it shows the cover, the title and artist, and **Previous**, **Play** or **Pause**, and **Next**. A vertical panel stacks the cover over the buttons. With nothing playing, or while gofi isn't running, it shows gofi's icon alone. Hovering over it shows the track.

- **A click** opens the popup.
- **A middle click** plays or pauses.
- **The wheel** turns the volume up or down by 1% a notch.

On the desktop, the widget takes any size you give it and keeps it, and picks a layout by its width and height:

| Layout    | When                                                                                      | Shows                                                                                                                                                                                       |
|-----------|-------------------------------------------------------------------------------------------|---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| Strip     | From 90 px tall and 162 px wider than tall, or 2.4 times as wide as tall, such as 416×112 | The cover, the title over the artist, and **Previous**, **Play** or **Pause** and **Next** under them, with a thin progress line along the bottom edge                                      |
| Bar       | Shorter than that and at least twice as wide as tall                                      | One row with the cover, the title (and the artist when it fits) and the controls at the right end. A narrow bar keeps **Play** or **Pause** alone                                               |
| Landscape | 1.25 to 2.4 times as wide as tall                                                         | The cover beside the title, artist, album, year and source, the seek bar and the controls, with **Shuffle** and **Repeat** when there is room. Large widgets add **Up next** and the volume |
| Portrait  | Narrower than that, from 180 px tall                                                      | The cover above the title and artist, **Up next** where it fits, the seek bar and the controls                                                                                              |
| Tiny      | Anything smaller                                                                          | The cover alone as a square, with **Play** or **Pause** over it while the pointer is on it                                                                                                  |

The cover, blurred and darkened, fills the widget behind it. A track without a cover, such as a radio station, shows gofi's icon in its place on the theme's background, and a track without a length has no seek bar. Left clicks act on the audio controls only. The right-click menu has **Copy title** while a track plays, which puts its title on the clipboard, **Open gofi**, which opens gofi in your terminal, **Start gofi** and **Quit gofi**. A middle click plays or pauses and the wheel changes the volume anywhere on the widget. The popup over the panel shows the same layouts.

The widget follows whichever gofi runs, with the TUI or as the background service. While none runs, it reads **gofi isn’t running** and offers **Start gofi**, which starts the background service. Adding the widget never starts gofi on its own. Use **Start at login** for that.

gofi talks to the widget on the session bus as `com.nickfedor.Gofi1`, and D-Bus starts the service when **Start gofi** asks for that name. A first install needs no restart, since the widget shows in **Add Widgets…** at once. After `task install` updates a widget already in your panel or on your desktop, run `task reload`, which restarts the Plasma shell so it loads the new widget. The desktop goes blank while the shell restarts, for up to 40 seconds when the old shell is slow to quit.

## Media Controls (MPRIS)

gofi registers on the session bus as `org.mpris.MediaPlayer2.gofi`. When that name is taken, such as by a second gofi with its own [data directory](../../reference/files/#another-data-directory), it registers as `org.mpris.MediaPlayer2.gofi.instance<PID>` instead.

[playerctl](https://github.com/altdesktop/playerctl) addresses it as `gofi`:

```bash
playerctl -p gofi play-pause
playerctl -p gofi next
playerctl -p gofi previous
playerctl -p gofi position 30
playerctl -p gofi position 10+
playerctl -p gofi volume 0.5
playerctl -p gofi shuffle Toggle
playerctl -p gofi loop Playlist
playerctl -p gofi metadata
```

| MPRIS                        | gofi                                                                                                           |
|------------------------------|----------------------------------------------------------------------------------------------------------------|
| Play, Pause, PlayPause, Stop | Resume, pause or stop. Stop keeps the queue                                                                    |
| Next, Previous               | As `n` and `p`, following the repeat mode                                                                      |
| Seek, SetPosition            | Seek within the track. Not possible while a station plays                                                      |
| Volume                       | gofi's volume, from 0.0 to 1.0                                                                                 |
| Shuffle                      | Shuffle on or off                                                                                              |
| LoopStatus                   | `None`, `Track` and `Playlist` are repeat off, one and all                                                     |
| Metadata                     | Title, artist, album and length, the file's location for a local track, and the cover, once gofi has it cached |
| Raise, Quit                  | For the background service, Raise opens the TUI in your terminal and Quit stops the service. A gofi that runs its own TUI reports that it can neither raise nor quit |
| OpenUri                      | Not supported, and refused                                                                                     |

While a station plays, the title is the song the station names, and the artist is the station.

gofi has no track list or playlists over MPRIS. The queue is the [Queue view](../tui/queue/) and [`gofi queue`](../../reference/cli-reference/queue/).

## Notifications

While music plays, gofi shows a desktop notification each time the track changes, with the title and artist as its summary and the album and year below. On a radio station, each new song the station names shows one too. A new notification replaces the one before, at most one every 2 seconds, and none shows at startup or when you resume the same track.

The notification server is whatever your desktop runs, such as GNOME Shell, KDE Plasma, mako or dunst. Without one, gofi logs that it could not show a notification and carries on.

To turn notifications off, also in a running gofi:

```bash
gofi config set notifications.enabled false
```

## Without a Session Bus

gofi finds the session bus through `DBUS_SESSION_BUS_ADDRESS`, or `$XDG_RUNTIME_DIR/bus`, and never starts one. Without it, as over a plain SSH login or on a console, media controls and notifications are off, gofi logs `integration is off`, and playback is unaffected. The [remote control commands](../remote-control/) work without a bus.
