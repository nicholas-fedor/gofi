// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

// Live is what a live stream says about itself when it opens, such as an internet radio
// station's. Each field is its zero value when the stream does not say.
type Live struct {
	// Name is the stream's own name, such as SomaFM: Groove Salad.
	Name string
	// Genre is the stream's genre, such as Ambient.
	Genre string
	// Description is the stream's description, such as Ambient beats & grooves.
	Description string
	// Format is how the stream is encoded. A stream reports its codec and bitrate.
	Format Format
	// Variable reports whether the bitrate follows the music, as a lossless stream's does.
	// Format.Bitrate is then only approximate.
	Variable bool
	// ICY reports whether the stream sends ICY metadata, which carries the titles of what is on
	// air.
	ICY bool
}
