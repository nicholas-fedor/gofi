# Desktop

- gofi builds for Linux, macOS, and Windows.
- Put Linux code in `_linux.go` files with an `_other.go` file that does nothing.
- MPRIS, notifications, and the tray icon share the session bus connection in `desktop/bus`. The Plasma widget reads MPRIS.
- To open the TUI from the desktop, `desktop/launcher` asks systemd over D-Bus to run the terminal. gofi starts no process for it.
- The terminal shows the track notifications where the desktop has no notification service.
- The user service, Start at login, and Open gofi need systemd. They must do no harm without it.
- Opening the TUI on `gofi serve` needs a Unix system. Check `ipc.CanAttach`.
