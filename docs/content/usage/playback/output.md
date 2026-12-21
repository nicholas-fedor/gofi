---
title: Audio Output
description: Gapless playback, the output sample rate, volume and mute, the audio backends, and the formats that need ffmpeg
weight: 5
---

## Gapless Playback

gofi plays consecutive tracks without a gap, from every source and in every format. While a track plays, gofi already opens the next one in the queue, and the next track starts on the next output sample. A server song is opened ahead with a read-ahead buffer, so the join does not wait for the network either. Repeat one loops a track the same way.

An MP3 file's encoder adds silence at its start and pads out its last frame. When the file's LAME tag says how much, as in files LAME encoded, gofi leaves that silence out, so the tracks of an album in MP3 join as the original audio did.

At a fixed sample rate, tracks with different rates join without a gap too, because each track is resampled to the output rate on its own. With the rate on Auto, tracks at the same rate join without a gap, and a change of rate leaves a short gap while gofi reopens its audio stream. Skipping with `n`, `p` or a jump is not a gapless join: gofi stops the current track and starts the new one.

## Sample Rate

gofi plays in stereo at the rate `audio.sample_rate` sets. It is `auto` by default, which plays each track at its own rate, as most Linux players do. PipeWire or PulseAudio then switch the device to that rate, or resample where the device cannot switch, such as a Bluetooth headset. Auto needs PipeWire or PulseAudio. Elsewhere it plays at 44.1 kHz.

PipeWire switches the device only to the rates `default.clock.allowed-rates` lists, and only while no other program plays. To let it take every rate gofi plays, list them in a file such as `~/.config/pipewire/pipewire.conf.d/rates.conf`, then restart PipeWire:

```text
context.properties = {
    default.clock.allowed-rates = [ 44100 48000 88200 96000 176400 192000 ]
}
```

A rate in Hz plays every track at that rate instead: 44100, 48000, 88200, 96000, 176400 or 192000. Tracks at another rate are resampled to it through a band-limited filter, or through soxr when ffmpeg decodes them and has it. The setting takes effect when gofi next starts:

```console
$ gofi config set audio.sample_rate 48000
audio.sample_rate = 48000 (takes effect after a restart)
```

Files with more than two channels play their front left and right channels.

## Volume and Mute

| Key      | Command             | Does                                             |
|----------|---------------------|--------------------------------------------------|
| `+`, `=` | `gofi volume +5`    | Volume up 5%                                     |
| `-`      | `gofi volume -- -5` | Volume down 5%                                   |
| `m`      |                     | Mute, or bring back the volume the mute kept     |
|          | `gofi volume 70`    | Set the volume to 70%                            |

The volume is gofi's own, from 0% to 100%, separate from your system's volume. It follows loudness, as your system's volume does. At 50%, gofi plays about 18 dB quieter than at 100%, and at 10% about 60 dB quieter. gofi keeps it across restarts. `m` mutes the output and keeps the volume, which the player then shows dimmed as `× 72%`, and a second `m` brings that level back. `+` or `-` during a mute ends it, stepping from the kept level. `gofi status` adds `muted` after the volume, and the media controls read the volume as 0% while it lasts. A restart starts unmuted. With the mouse, the wheel over the volume label changes it by 1% a notch, and a click on it mutes or unmutes, as `m` does.

## Audio Backends

| System  | Output                                                                                                                  |
|---------|-------------------------------------------------------------------------------------------------------------------------|
| Linux   | PulseAudio, or PipeWire through its PulseAudio server (`pipewire-pulse`). Without either, ALSA through `libasound.so.2` |
| macOS   | Core Audio, through Audio Queue Services                                                                                |
| Windows | WASAPI, or WinMM where WASAPI is not available                                                                          |

gofi plays through the system's default output device. On Linux, to play through another device, move gofi's stream in your desktop's sound settings or in `pavucontrol`. PulseAudio and WirePlumber, which runs PipeWire's sessions, remember the device for gofi's stream and use it again the next time gofi plays.

gofi is built without cgo, so none of these is needed at build time. On Linux, gofi talks to the PulseAudio server directly and loads `libasound.so.2` only when it falls back to ALSA. Audio plays on the machine that runs gofi, so over SSH it plays on the remote machine.

When gofi cannot open the audio device, the TUI does not start, and gofi prints the reason with a hint to run [`gofi doctor`](../../../reference/troubleshooting/#gofi-doctor). A device that fails while music plays stops playback, with an **Audio device unavailable** toast.

## Formats That Need ffmpeg

gofi decodes MP3, MP2, FLAC, Ogg Vorbis and WAV itself. Its [MPEG audio decoder](https://github.com/nicholas-fedor/mp3-decoder) plays Layers I, II and III of MPEG-1, MPEG-2 and MPEG-2.5, free-format files among them. These play through [ffmpeg](https://ffmpeg.org), when it is installed:

- Files ending in `.m4a`, `.m4b`, `.mp4`, `.aac`, `.opus`, `.webm`, `.mka`, `.wma`, `.aif`, `.aiff`, `.ape` and `.wv`, which covers AAC, ALAC, Opus, WMA, AIFF, Monkey's Audio and WavPack.
- Streams that a server or a radio station sends as AAC, MP4, Opus or WebM audio, [HLS stations](../../../sources/radio/#hls-stations) whose segments are AAC or MPEG-TS, and podcast episodes in those formats.
- The audio of [YouTube](../../../sources/youtube/) and [SoundCloud](../../../sources/soundcloud/), which they send as Opus or AAC.

gofi looks for `ffmpeg` on your `PATH` when its player starts, in the TUI or in `gofi serve`, so restart gofi after installing it. `gofi serve` run as the systemd user service looks on the service's `PATH`. Without it, those tracks fail with an **ffmpeg not installed** toast, and `gofi doctor` warns that AAC, M4A, Opus and some radio stations do not play.
