---
title: Audio
description: Output, sample rate, volume, formats, ReplayGain, and the equalizer
weight: 32
---

## Output

gofi plays through the system's default output device. On Linux, use your desktop's sound settings or `pavucontrol` to move gofi to another device. The sound server remembers your choice.

Playback is gapless while the sample rate stays the same.

## Sample Rate

- With PipeWire or PulseAudio, each track plays at its own sample rate.
- Everywhere else, gofi plays at 44.1 kHz.

To use one fixed rate, set it and restart gofi.

```bash
gofi config set audio.sample_rate 48000
```

PipeWire switches only between the rates it is configured to allow. To allow them all:

1. Create `~/.config/pipewire/pipewire.conf.d/rates.conf` with the lines below.
2. Restart PipeWire.

```text
context.properties = {
    default.clock.allowed-rates = [ 44100 48000 88200 96000 176400 192000 ]
}
```

## Volume

gofi's volume is separate from your system's. Press `+` or `-` to change it and `m` to mute. You can also use the shell.

```bash
gofi volume 70
gofi volume +5
gofi volume -- -5
```

## Formats

| Decoder  | Formats                                                   |
|----------|-----------------------------------------------------------|
| Built in | MP3, MP2, FLAC, Ogg Vorbis, WAV                           |
| ffmpeg   | AAC, ALAC, Opus, WebM, WMA, AIFF, Monkey's Audio, WavPack |

YouTube and SoundCloud also need ffmpeg. Restart gofi after you install it.

Multichannel files play their front left and right channels only.

## ReplayGain

ReplayGain evens out the loudness of your tracks. It uses values stored in their tags or on your server. It is off by default.

```bash
gofi config set audio.replaygain auto
```

| Mode    | Does                                                                         |
|---------|------------------------------------------------------------------------------|
| `track` | Plays every track at the same loudness                                       |
| `album` | Keeps the loudness differences within an album                               |
| `auto`  | Uses `album` while tracks of one album play in a row. Uses `track` otherwise |

Adjust it in Settings › Playback:

- **Preamp** raises or lowers every track that has ReplayGain data.
- **Fallback gain** applies to tracks without ReplayGain data.
- **Prevent clipping** lowers the gain of a track that would otherwise distort.

## Equalizer

Open it with **Edit…** in Settings › Playback. It has ten bands, a preamp, and presets.

| Key      | Does                        |
|----------|-----------------------------|
| `←`, `→` | Choose a slider or a preset |
| `↑`, `↓` | Change the slider by 1 dB   |
| `0`      | Reset the slider            |
| `enter`  | Save                        |
| `esc`    | Cancel                      |

When you boost a band, gofi lowers the volume of the whole track to prevent clipping.
