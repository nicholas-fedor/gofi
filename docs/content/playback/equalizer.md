---
title: Equalizer
description: The 10-band graphic equalizer, its preamp and presets, and how it keeps a boost from clipping
weight: 4
---

gofi has a 10-band graphic equalizer in its audio engine, so it shapes every source alike: local files, server songs, podcasts and internet radio. It is off by default. Turning it on changes nothing until you raise or lower a band.

## In the TUI

**Settings › Playback** ends with the Equalizer row. It shows the preset in use, or **Off**. **Edit…** opens the Equalizer dialog, with a slider for the preamp and for each band. Each change plays at once.

| Key               | Does                                                                          |
|-------------------|-------------------------------------------------------------------------------|
| `←` `→`           | Moves between the sliders, steps the preset, or turns the equalizer on or off |
| `↑` `↓`           | Raises or lowers the slider in focus by 1 dB                                  |
| `0`               | Sets the slider in focus to 0 dB                                              |
| `tab` `shift+tab` | Moves between the preset, **On** and **Off**, the sliders and the buttons     |
| `enter`           | Closes the dialog and keeps the changes                                       |
| `esc`             | Puts back the equalizer as it was when the dialog opened                      |

The presets are **Flat**, **Bass boost**, **Treble boost**, **Loudness**, **Vocal** and **Bass cut**. A curve that is none of them reads **Custom**. Picking a preset or moving a slider turns the equalizer on. With the mouse, a click on a slider sets it to the gain of that row, the wheel moves the slider in focus, and a click on `‹` or `›` picks a preset.

## From the Shell

```bash
gofi config set audio.equalizer true
```

## The Bands

Each band is an octave wide, at the ISO octave centres. Each takes a gain in dB from -12 to 12.

| Setting               | Band   |
|-----------------------|--------|
| `audio.equalizer_31`  | 31 Hz  |
| `audio.equalizer_63`  | 63 Hz  |
| `audio.equalizer_125` | 125 Hz |
| `audio.equalizer_250` | 250 Hz |
| `audio.equalizer_500` | 500 Hz |
| `audio.equalizer_1k`  | 1 kHz  |
| `audio.equalizer_2k`  | 2 kHz  |
| `audio.equalizer_4k`  | 4 kHz  |
| `audio.equalizer_8k`  | 8 kHz  |
| `audio.equalizer_16k` | 16 kHz |

`audio.equalizer_preamp`, from -12 to 12 dB, raises or lowers the whole sound. A negative value needs `--` before it, so that it is not read as a flag:

```bash
gofi config set audio.equalizer_31 6
gofi config set audio.equalizer_16k -- -3
```

## Clipping

A boosted band could push music mastered near full scale past it, where it clips. gofi takes the largest boost off the whole sound, so with the bass up 6 dB the bass plays as loud as before and everything else plays 6 dB softer. Raise the volume or the preamp to make up for it.

## Live Changes

Every equalizer setting applies at once, also in a running gofi, after the fraction of a second of sound the output has read ahead. A track at a sample rate too low for the top bands, such as some internet radio, plays without them.
