// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package details

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestPlayRows covers the row of a track's plays:
//   - gofi's count alone, with when it last played.
//   - the server's count on its source after gofi's, with the later last play of the two.
//   - a server count alone with no date, which shows no last play.
//   - no row for a track never played.
func TestPlayRows(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 4, 22, 0, 0, 0, time.UTC)
	yesterday, lastWeek := now.Add(-24*time.Hour), now.Add(-7*24*time.Hour)

	// tests lists each count with the rows it shows.
	tests := []struct {
		name    string
		counted countedMsg
		want    []detailRow
	}{
		{
			name:    "gofi alone",
			counted: countedMsg{ref: "r", gofi: catalog.PlayCount{Last: lastWeek, Count: 12}, server: catalog.PlayCount{}, served: false},
			want:    []detailRow{{Label: playsLabel, Value: "12 · last played 27 Nov"}},
		},
		{
			name: "and the server",
			counted: countedMsg{
				ref: "r", gofi: catalog.PlayCount{Last: lastWeek, Count: 12},
				server: catalog.PlayCount{Last: yesterday, Count: 1048}, served: true,
			},
			want: []detailRow{{Label: playsLabel, Value: "12 · 1,048 on Navidrome · last played yesterday"}},
		},
		{
			name: "a server count with no date",
			counted: countedMsg{
				ref: "r", gofi: catalog.PlayCount{Last: time.Time{}, Count: 0},
				server: catalog.PlayCount{Last: time.Time{}, Count: 3}, served: true,
			},
			want: []detailRow{{Label: playsLabel, Value: "3 on Navidrome"}},
		},
		{
			name:    "never played",
			counted: countedMsg{ref: "r", gofi: catalog.PlayCount{}, server: catalog.PlayCount{}, served: true},
			want:    nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, playRows(&tt.counted, "Navidrome", now))
		})
	}
}
