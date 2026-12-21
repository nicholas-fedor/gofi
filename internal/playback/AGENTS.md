# Playback

## Controller

- One goroutine owns all playback state.
- A command is a method that sends on the command channel and waits for the reply.
- State goes out as versioned, immutable snapshots. `Subscribe` delivers only the latest one and drops older ones.
- The controller opens every item through its `playback.Opener`, which `internal/playback/open` implements.
- It gets the titles and details of a live stream only through `audio.LiveFeed`.
- It keeps a live stream connected only while it is about to be heard. Pausing closes the stream and resuming opens it again. After a track, the stream opens once that track is decoded.
- Cover rapid skips and seeks with a race test.

## Subscribers

- The TUI, the IPC server, and the integrations are subscribers. They change playback only through commands and keep no copy of its state.
- Take a `playback.Subscriber`.
- A desktop integration implements `followers.Follower` and runs under `followers.Supervise`, which gives each run its own subscription and retries a failed one.
- A setting that turns an integration on and off is a `followers.Gate`.
- Code that counts plays measures snapshots through `playback/plays`. Each rule sets its own thresholds.
