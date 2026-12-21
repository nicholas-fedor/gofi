# Library

- A library imports no source driver and nothing from `cli` or `tui`. It uses only the root package of `internal/audio`.
- Only `rpc*.go` files import `internal/ipc`.
- Return a `refusal.New` sentinel for a mistake by the caller. The socket reports it as a refusal.
- The favorites, history, playlists, and stations libraries report each change through `OnChange`.

Libraries use these file names.

| File                      | Contains                                                         |
|---------------------------|------------------------------------------------------------------|
| A file named for its rows | The library                                                      |
| `rpc.go`                  | Its `ipc.Method` values, `Serve`, and the `Remote` client        |
| `rpcremote.go`            | The `Remote` client when `rpc.go` would be longer than 400 lines |

`Remote` implements the same `Service` as the local library.
