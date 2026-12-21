# Build and Packaging

- Only the Linux archives and packages include desktop files.
- The `gofi` package holds the binary, the app entry, the icons, and the D-Bus activation file. Every format but apk also has the systemd unit.
- `gofi-plasma-widget` contains only the Plasma widget and depends on `gofi`. Put nothing for Plasma in the `gofi` package.
- The widget's rpm recommends `plasma-workspace` instead of requiring it because openSUSE uses the name `plasma6-workspace`.
- `task install` installs each part only where the system supports it and reports what it skipped.
