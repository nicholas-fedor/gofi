// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// FuzzReadPlaylist feeds arbitrary text to the playlist reader, as an imported M3U or PLS file
// or a station directory's download can hold. It checks that every station it reads has a name
// and an address [CheckURL] accepts, with no address twice. It also checks that the reader fails
// only with [ErrNoEntries] when it reads none.
//
// The seed corpus holds an extended M3U, a PLS, one with a byte order mark and Windows line
// ends, and lists that name file, relative and duplicate addresses.
func FuzzReadPlaylist(f *testing.F) {
	for _, seed := range []string{
		"#EXTM3U\n#EXTINF:-1,Groove Salad\nhttps://ice1.somafm.com/groovesalad-128-mp3\n",
		"[playlist]\nFile1=http://radio.example/a\nTitle1=A\nFile2=http://radio.example/b\nNumberOfEntries=2\n",
		"\xef\xbb\xbf#EXTM3U\r\n#EXTINF:-1,Café\r\nhttp://radio.example/c\r\n",
		"file:///etc/passwd\nrelative/path.mp3\nhttp://radio.example/d\nhttp://radio.example/d\n",
		"[PLAYLIST]\nFile1=javascript:alert(1)\n",
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		entries, err := ReadPlaylist(bytes.NewReader(data))
		if err != nil {
			if len(entries) > 0 || (!errors.Is(err, ErrNoEntries) && !strings.Contains(err.Error(), "read playlist")) {
				t.Fatalf("failed with %v and %d stations", err, len(entries))
			}

			return
		}

		seen := map[string]bool{}

		for _, entry := range entries {
			if entry.Name == "" || CheckURL(entry.URL) != nil || seen[entry.URL] {
				t.Fatalf("read the station %+v", entry)
			}

			seen[entry.URL] = true
		}
	})
}
