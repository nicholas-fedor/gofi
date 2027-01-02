// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package id3

import (
	"slices"
	"strconv"
	"strings"
)

// genreNames lists the genres by their number. ID3v1 defines the first 80, and Winamp added the others.
var genreNames = [...]string{
	"Blues", "Classic Rock", "Country", "Dance", "Disco", "Funk", "Grunge", "Hip-Hop", "Jazz", "Metal",
	"New Age", "Oldies", "Other", "Pop", "R&B", "Rap", "Reggae", "Rock", "Techno", "Industrial", "Alternative",
	"Ska", "Death Metal", "Pranks", "Soundtrack", "Euro-Techno", "Ambient", "Trip-Hop", "Vocal", "Jazz+Funk",
	"Fusion", "Trance", "Classical", "Instrumental", "Acid", "House", "Game", "Sound Clip", "Gospel", "Noise",
	"AlternRock", "Bass", "Soul", "Punk", "Space", "Meditative", "Instrumental Pop", "Instrumental Rock",
	"Ethnic", "Gothic", "Darkwave", "Techno-Industrial", "Electronic", "Pop-Folk", "Eurodance", "Dream",
	"Southern Rock", "Comedy", "Cult", "Gangsta", "Top 40", "Christian Rap", "Pop/Funk", "Jungle",
	"Native American", "Cabaret", "New Wave", "Psychedelic", "Rave", "Showtunes", "Trailer", "Lo-Fi", "Tribal",
	"Acid Punk", "Acid Jazz", "Polka", "Retro", "Musical", "Rock & Roll", "Hard Rock", "Folk", "Folk-Rock",
	"National Folk", "Swing", "Fast Fusion", "Bebop", "Latin", "Revival", "Celtic", "Bluegrass", "Avantgarde",
	"Gothic Rock", "Progressive Rock", "Psychedelic Rock", "Symphonic Rock", "Slow Rock", "Big Band", "Chorus",
	"Easy Listening", "Acoustic", "Humor", "Speech", "Chanson", "Opera", "Chamber Music", "Sonata", "Symphony",
	"Booty Bass", "Primus", "Porn Groove", "Satire", "Slow Jam", "Club", "Tango", "Samba", "Folklore",
	"Ballad", "Power Ballad", "Rhythmic Soul", "Freestyle", "Duet", "Punk Rock", "Drum Solo", "A Cappella",
	"Euro-House", "Dance Hall", "Goa", "Drum & Bass", "Club-House", "Hardcore", "Terror", "Indie", "Britpop",
	"Afro-Punk", "Polsk Punk", "Beat", "Christian Gangsta Rap", "Heavy Metal", "Black Metal", "Crossover",
	"Contemporary Christian", "Christian Rock", "Merengue", "Salsa", "Thrash Metal", "Anime", "JPop",
	"Synthpop", "Christmas", "Art Rock", "Baroque", "Bhangra", "Big Beat", "Breakbeat", "Chillout",
	"Downtempo", "Dub", "EBM", "Eclectic", "Electro", "Electroclash", "Emo", "Experimental", "Garage",
	"Global", "IDM", "Illbient", "Industro-Goth", "Jam Band", "Krautrock", "Leftfield", "Lounge", "Math Rock",
	"New Romantic", "Nu-Breakz", "Post-Punk", "Post-Rock", "Psytrance", "Shoegaze", "Space Rock", "Trop Rock",
	"World Music", "Neoclassical", "Audiobook", "Audio Theater", "Neue Deutsche Welle", "Podcast",
	"Indie Rock", "G-Funk", "Dubstep", "Garage Rock", "Psybient",
}

// GenreName returns the name of a genre.
//
// Parameters:
//   - number: the genre's number, from 0.
//
// Returns:
//   - string: the name, or "" for a number without a genre.
func GenreName(number int) string {
	if number < 0 || number >= len(genreNames) {
		return ""
	}

	return genreNames[number]
}

// Genre returns the genre that the text of a TCON frame means. The text can be a name, a genre's number, or
// numbers in parentheses with a name after them, such as "(4)Eurodisco".
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - string: the genres' names with a space between them, each one once.
func Genre(text string) string {
	if name := numberedGenre(text); name != "" {
		return name
	}

	var names []string

	for {
		name, rest, ok := cutGenre(text)
		if !ok {
			break
		}

		if !slices.Contains(names, name) {
			names = append(names, name)
		}

		text = strings.TrimSpace(rest)
	}

	// A name that starts with a parenthesis has two of them.
	if strings.HasPrefix(text, "((") {
		text = text[1:]
	}

	if text != "" && !slices.Contains(names, text) {
		names = append(names, text)
	}

	return strings.Join(names, " ")
}

// cutGenre takes a genre in parentheses off the front of a text.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - name: the genre's name.
//   - rest: what follows the parentheses.
//   - ok: whether the text starts with a genre in parentheses.
//
//nolint:nonamedreturns // Same-type returns need names.
func cutGenre(text string) (name, rest string, ok bool) {
	inner, found := strings.CutPrefix(text, "(")
	if !found {
		return "", "", false
	}

	inner, rest, found = strings.Cut(inner, ")")
	if !found {
		return "", "", false
	}

	name = numberedGenre(inner)

	return name, rest, name != ""
}

// numberedGenre returns the genre a number or a two-letter code in a TCON frame stands for.
//
// Parameters:
//   - code: the number, or "RX" or "CR".
//
// Returns:
//   - string: the name, or "" for any other text.
func numberedGenre(code string) string {
	switch code {
	case "RX":
		return "Remix"
	case "CR":
		return "Cover"
	default:
	}

	number, err := strconv.ParseUint(code, 10, 8)
	if err != nil {
		return ""
	}

	return GenreName(int(number))
}
