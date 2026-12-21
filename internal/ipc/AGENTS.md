# IPC

## Single Instance

- The running gofi holds a file lock. It owns playback, the database writer, and the socket.
- A command that changes state is a client of the running gofi. Without one, it takes the same lock before it writes to the database.

## Protocol

- Messages are newline-delimited JSON modeled on JSON-RPC 2.0. The handshake has a version.
- `internal/ipc` is only the transport. Of gofi's packages, it imports only `internal/dirs`.
- Each domain declares its methods in its own package, registers them with `Serve`, and provides a `Remote` client. A command calls the same interface with or without a running gofi.
- When the socket path is too long, `dirs.Dirs.Socket` uses a private directory under `$TMPDIR` that it checks for ownership.

## Attached Terminals

- `gofi serve` runs a TUI on the terminal that attaches. A new terminal takes over from the last one.
- With `ui.resume` on, the same TUI model moves to the new terminal.
- The client passes its terminal's file descriptors and only the environment variables that describe the terminal. Keys, credentials, and the rest of the environment never cross the socket.
- `ipc/attach` imports only `ipc` and `ipc/tty`.
