# Scrobbling

- Each service a user links is a `scrobble.Service`. It declares its names, setting, credentials, accepted plays, `Sender`, and sign-in methods.
- Add a service to the `scrobble.Services` list in `internal/app`. The dispatcher, `gofi scrobble`, and the Settings view all read that list.
- A music server is not a service. It hears of its own tracks through `source.Reporter`.
- Read credentials from the shared `secrets.Holder`.
- Report to the TUI through the `changes.Bus`.
