// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package id3

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestGenreName covers the ends of the list and of its parts, and numbers without a genre.
func TestGenreName(t *testing.T) {
	t.Parallel()

	for number, want := range map[int]string{
		-1: "", 0: "Blues", 17: "Rock", 40: "AlternRock", 79: "Hard Rock", 80: "Folk", 125: "Dance Hall", 126: "Goa",
		147: "Synthpop", 191: "Psybient", 192: "", 255: "",
	} {
		t.Run(strconv.Itoa(number), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, want, GenreName(number))
		})
	}
}

// TestGenre covers the forms of a TCON frame's text.
func TestGenre(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]string{
		"Shoegaze":         "Shoegaze",
		"17":               "Rock",
		"(17)":             "Rock",
		"(17)Rock":         "Rock",
		"(4)Eurodisco":     "Disco Eurodisco",
		"(4) Eurodisco":    "Disco Eurodisco",
		"(51)(39)":         "Techno-Industrial Noise",
		"(RX)(CR)":         "Remix Cover",
		"((I hate genres)": "(I hate genres)",
		"(4)((Euro)":       "Disco (Euro)",
		"(255)":            "(255)",
		"(-1)x":            "(-1)x",
		"(17":              "(17",
		"1999":             "1999",
		"":                 "",
	} {
		t.Run(strconv.Quote(text), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, want, Genre(text))
		})
	}
}

// TestGenreRepeated covers a megabyte of genres in parentheses, which reads in time that grows with its size
// alone.
func TestGenreRepeated(t *testing.T) {
	t.Parallel()

	start := time.Now()

	assert.Equal(t, "Blues Rock", Genre(strings.Repeat("(0)(17)", 150_000)))
	assert.Less(t, time.Since(start), 10*time.Second)
}
