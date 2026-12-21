---
title: Desktop Integration
description: Media keys, notifications, the tray icon, and the Plasma widget on Linux
weight: 42
---

These features work on Linux only.

## Media Controls

Media keys and your desktop's media controls work with gofi through MPRIS. You can also use [playerctl](https://github.com/altdesktop/playerctl).

```bash
playerctl -p gofi play-pause
playerctl -p gofi next
```

## Notifications

gofi sends a notification when the track changes. This turns it off.

```bash
gofi config set notifications.enabled false
```

## Tray Icon

The [background service](../service/) shows a tray icon. Most Linux desktops and waybar support it. GNOME needs the [AppIndicator extension](https://extensions.gnome.org/extension/615/appindicator-support/).

| Action       | Does                    |
|--------------|-------------------------|
| Click        | Open gofi in a terminal |
| Middle-click | Play or pause           |
| Wheel        | Change the volume       |
| Right-click  | Open the playback menu  |

In Settings › Desktop, **Terminal** picks the terminal that opens gofi and **Tray icon** hides the icon.

## Plasma Widget

The widget shows the current track with playback controls. [Installation](../../getting-started/installation/#plasma-widget) covers how to install it and add it to your panel.

| Action       | Does                                  |
|--------------|---------------------------------------|
| Click        | Open the full controls from the panel |
| Middle-click | Play or pause                         |
| Wheel        | Change the volume                     |
| Right-click  | Start gofi, open it, or quit it        |
