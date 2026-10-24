// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"fmt"
	"strconv"
)

// The output sample rate.
const (
	// SampleRateKey is the output sample rate: auto, or a rate in Hz.
	SampleRateKey = "audio.sample_rate"
	// SampleRateAuto is the rate [Settings.SampleRate] returns for auto, which plays each track at
	// its own rate.
	SampleRateAuto = 0
)

// gainRange is the range of the ReplayGain preamp and fallback gain, in dB.
const gainRange = 15

// SampleRate returns the output sample rate setting.
//
// Parameters:
//   - ctx: bounds the read.
//
// Returns:
//   - int: the rate in Hz, or [SampleRateAuto].
//   - error: the read failure.
func (s *Settings) SampleRate(ctx context.Context) (int, error) {
	value, err := s.Get(ctx, SampleRateKey)
	if err != nil {
		return 0, err
	}

	return ParseSampleRate(value.Text)
}

// ParseSampleRate reads the text of the output sample rate setting, for a caller that holds its
// value rather than the settings.
//
// Parameters:
//   - text: the setting's text, such as auto or 96000.
//
// Returns:
//   - int: the rate in Hz, or [SampleRateAuto].
//   - error: [ErrInvalidValue] for text that is neither.
func ParseSampleRate(text string) (int, error) {
	if text == textAuto {
		return SampleRateAuto, nil
	}

	rate, err := strconv.Atoi(text)
	if err != nil || rate <= 0 {
		return 0, fmt.Errorf("%w: %s is %q", ErrInvalidValue, SampleRateKey, text)
	}

	return rate, nil
}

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
			Key:     SampleRateKey,
			Doc:     "Output sample rate: auto plays each track at its own rate, or a rate in Hz",
			Kind:    KindString,
			Default: textAuto,
			Choices: []string{textAuto, "44100", "48000", "88200", "96000", "176400", "192000"},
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
