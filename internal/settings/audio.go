// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

// gainRange is the range of the ReplayGain preamp and fallback gain, in dB.
const gainRange = 15

// audioDefs returns the settings of the audio output and ReplayGain.
//
// ReplayGain is off by default, so gofi plays every file as it is until the user turns it on.
// Libraries are often only partly tagged, and the tracks without gain data would then play
// louder than the tagged ones around them. The clip limit is on, because it only ever lowers a
// gain. The preamp and the fallback gain are 0 dB, so a tagged track plays at the ReplayGain
// reference and an untagged one plays unchanged.
//
// Returns:
//   - []Def: the settings, in list order.
func audioDefs() []Def {
	gains := &Bounds{Min: -gainRange, Max: gainRange}

	return []Def{
		{
			Key:     "audio.sample_rate",
			Doc:     "Output sample rate in Hz",
			Kind:    KindInt,
			Default: "44100",
			Choices: []string{"44100", "48000", "96000"},
			Bounds:  nil,
			Restart: true,
		},
		{
			Key:     "audio.replaygain",
			Doc:     "ReplayGain: off, track, album, or auto for album gain next to a same-album track in play order",
			Kind:    KindString,
			Default: "off",
			Choices: []string{"off", "track", "album", textAuto},
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     "audio.replaygain_preamp",
			Doc:     "Gain in dB added to each track's ReplayGain, from -15 to 15",
			Kind:    KindFloat,
			Default: "0",
			Choices: nil,
			Bounds:  gains,
			Restart: false,
		},
		{
			Key:     "audio.replaygain_clip",
			Doc:     "Whether ReplayGain is lowered where it would make a track's peak clip",
			Kind:    KindBool,
			Default: textOn,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     "audio.replaygain_fallback",
			Doc:     "Gain in dB of tracks without ReplayGain data, from -15 to 15",
			Kind:    KindFloat,
			Default: "0",
			Choices: nil,
			Bounds:  gains,
			Restart: false,
		},
	}
}
