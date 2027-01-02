// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestTrackIdentity covers a track listed once without its file and once with it. Each has its own identity, so a copy
// that reads both keeps the playable one.
func TestTrackIdentity(t *testing.T) {
	t.Parallel()

	track := catalog.DatedTrack{Track: catalog.Track{Ref: "tr-1", Title: "One"}}
	assert.Equal(t, "tr-1", trackIdentity(&track))

	track.Unplayable = true
	assert.NotEqual(t, "tr-1", trackIdentity(&track))
}

// TestCopyPages covers a listing with pages that have no new row. One such page is passed over, since rows can
// move to later pages during a copy. A second one in a row fails the copy, since the server ignores the offset.
func TestCopyPages(t *testing.T) {
	t.Parallel()

	// tests lists the listings.
	tests := []struct {
		// wantErr is the failure of the copy, or nil.
		wantErr error
		// page returns the page of the listing at an offset.
		page func(offset int) []string
		// name names the case.
		name string
		// want are the rows handed on.
		want []string
		// total is the size the listing gives.
		total int
		// asked is how many pages are asked for.
		asked int
	}{
		{
			name: "one repeated page", want: []string{"a", "b", "c"}, total: catalog.TotalUnknown, asked: 4,
			page: func(offset int) []string { return paged([]string{"a", "b", "a", "b", "c"}, offset, 2) },
		},
		{
			name: "one repeated page with a size", want: []string{"a", "b", "c"}, total: 5, asked: 3,
			page: func(offset int) []string { return paged([]string{"a", "b", "a", "b", "c"}, offset, 2) },
		},
		{
			name: "the same page each time", want: []string{"a", "b"}, total: catalog.TotalUnknown, asked: 3,
			wantErr: errRepeats,
			page:    func(int) []string { return []string{"a", "b"} },
		},
		{
			name: "the same page up to the size", want: []string{"a", "b"}, total: 3, asked: 3,
			wantErr: errRepeats,
			page:    func(int) []string { return []string{"a", "b"} },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var (
				asked int
				kept  []string
			)

			err := copyPages(
				func(offset int) (catalog.Page[string], error) {
					asked++

					return catalog.Page[string]{Items: tt.page(offset), Total: tt.total}, nil
				},
				func(row *string) string { return *row },
				func(rows []string) error {
					kept = append(kept, rows...)

					return nil
				},
			)
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, kept)
			assert.Equal(t, tt.asked, asked)
		})
	}
}
