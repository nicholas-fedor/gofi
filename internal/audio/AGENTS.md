# Audio

## Audio Thread

`engine.Engine` and everything below it runs in the output's read goroutine. That code must follow these rules.

- Do not use the network or log. Reading local files is fine because the output reads ahead.
- Do not call the playback controller.
- Do not hold a lock for more than 1,024 frames.
- Signal outward only with a non-blocking send on a channel with a buffer of 1.
- Never return an error other than `io.EOF` to oto or a device stream. It closes the player permanently. Play silence and report the failure through the signal channel.

## Output

- Open the output once per process. oto allows one context.
- Do not use `beep/speaker`.
- With `audio.sample_rate` on `auto`, `output.Following` plays each track at its own rate on Linux. It reopens its device stream between tracks. The playback controller must not depend on the switch.
- Elsewhere and with a fixed rate, tracks at another rate go through the band-limited filter in `audio/resample`. Do not resample without a low-pass filter.

## Decoders

- `decode.Open` picks the decoder by codec.
- The caller owns the handle a decoder reads from. Do not close it in the function that returns the decoder.

## ffmpeg

- Run ffmpeg only from `internal/audio/ffmpeg`.
- Find it with `exec.LookPath`. Do not use a shell.
- Tie the process to the context and always call `Wait`.
