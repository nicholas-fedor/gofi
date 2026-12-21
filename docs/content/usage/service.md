---
title: Background Service
description: Run gofi without an open terminal
weight: 41
---

`gofi serve` plays music without a terminal. The Linux packages install it as a systemd user service.

```bash
systemctl --user start gofi
```

Running `gofi` also starts the installed service. On other systems, run `gofi serve` yourself.

While it runs:

- `gofi` opens the TUI on Linux and macOS.
- `q` closes the TUI and the music keeps playing.
- `Q` or `gofi quit` stops gofi.
- The [remote control commands](../remote-control/) work from any terminal.

## Starting at Login

Turn on **Start at login** in Settings › Desktop. You can also use the shell. This needs systemd.

```bash
gofi config set desktop.autostart true
```

## Service Sandbox

The systemd service can write only to gofi's default folders. If you moved them with `XDG_DATA_HOME` or `XDG_STATE_HOME`, add yours with `systemctl --user edit gofi`.

```ini
[Service]
ReadWritePaths=/path/to/data/gofi /path/to/state/gofi
```

The service does not start on a system without unprivileged user namespaces. Turn off the parts that need them in the same file.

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
