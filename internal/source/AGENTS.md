# Sources

## Drivers

- A driver imports no other driver.
- A driver does not import `internal/playback` or the audio engine, decoders, or output. It hands out encoded streams in `internal/audio` types. The local scanner is the one exception because it decodes files to read their length.
- Track IDs are opaque.
- Add credentials to a request only when a stream opens. Never store the resulting URL.
- A source whose items are live says so with `source.Player.Live`.
- A source's capabilities are fields of `source.Connection` and `source.Player`. Never find them with a type assertion.
- `source.Connection.Check` runs for every server each time the TUI starts. Keep it to the least that shows the source answers. Everything slower belongs in `Test`, which the user asks for.
- `source.Connection.ServiceStatus` turns connected only after an HTTP response. Call `source.Answered` where a driver gets an answer from its service another way, such as through yt-dlp.
- The registry lists local files first.

Drivers use these file names.

| File        | Contains                                                          |
|-------------|-------------------------------------------------------------------|
| `kind.go`   | The `accounts.Kind` of a source with an account                   |
| `source.go` | The player                                                        |
| `browse.go` | Listings                                                          |
| `search.go` | Search                                                            |
| `stream.go` | Opening and seeking                                               |
| `map.go`    | Conversion of the service's values to `catalog` and `audio` types |
| `client.go` | The API client, unless it has a subpackage                        |

[internal/accounts/AGENTS.md](../accounts/AGENTS.md) covers how a driver declares its account.

## YouTube

- Ask YouTube itself through `youtube/innertube` first and run yt-dlp when that fails. YouTube documents none of that API and changes it without notice. Keep the yt-dlp run of every step.
- `youtube/innertube` returns an error for an answer it cannot read, never an empty result.
- Only `youtube/refusal` decides what went wrong from YouTube's reason or HTTP status. Both ways to ask use it. A request may still act on a status itself. `ranged.Client.Get` asks again when a new URL answers HTTP 403, and `service.Art` returns `source.ErrNoArt` for an HTTP 404.
- Run yt-dlp only from `youtube/ytdlp`. Follow the [ffmpeg rules](../audio/AGENTS.md#ffmpeg) and put `--` before every link.
- The driver shares code with the frontends only through `youtube/browsers`, `youtube/links`, `youtube/login`, and `youtube/ytdlp/toolchain`. These import no driver.

## Local Files

- The index keeps the order of each recent listing in memory. A page must cost the same at any depth and in any order.
- A trigger raises `listing_version` when a change to `tracks` affects a listing. The index then reads the order again.
- Read a page's rows in the same snapshot as the version with `store.View`.
- Names sort by the keys stored beside them. A key is the sort tag or the name without a leading article. `sortkeys` updates the keys when `library.articles` changes.
- The frontends show scan and watch status through the types in `internal/source`.
