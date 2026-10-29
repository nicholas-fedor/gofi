// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"strings"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
)

// Picks remembers the radio-browser.info IDs of the stations played straight from the
// directory, by stream URL. [SendClicks] then counts their starts as it counts the starts of the
// stations added from there. It keeps the IDs in memory alone, for the run. Its methods are safe
// to call from several goroutines.
type Picks struct {
	// ids holds the IDs by stream URL.
	ids map[string]string
	// mu guards ids.
	mu sync.Mutex
}

// maxPicks is the most stations Picks remembers. A pick past it makes room by leaving out
// another.
const maxPicks = 256

// NewPicks returns a Picks that remembers no station.
//
// Returns:
//   - *Picks: the picks.
func NewPicks() *Picks {
	return &Picks{ids: map[string]string{}, mu: sync.Mutex{}}
}

// Note remembers the ID of the station a stream URL plays, unless the ID is not a UUID.
//
// Parameters:
//   - rawURL: the station's stream URL.
//   - id: the station's UUID in radio-browser.info, in any case.
func (p *Picks) Note(rawURL, id string) {
	if !directory.ValidID(id) || rawURL == "" {
		return
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if _, known := p.ids[rawURL]; !known && len(p.ids) >= maxPicks {
		for other := range p.ids {
			delete(p.ids, other)

			break
		}
	}

	p.ids[rawURL] = strings.ToLower(strings.TrimSpace(id))
}

// id returns the ID of the station a stream URL plays, as Note remembered it.
//
// Parameters:
//   - rawURL: the stream URL.
//
// Returns:
//   - string: the UUID, or "" when no pick has that stream.
func (p *Picks) id(rawURL string) string {
	if p == nil {
		return ""
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	return p.ids[rawURL]
}
