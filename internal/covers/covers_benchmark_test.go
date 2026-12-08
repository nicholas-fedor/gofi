// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package covers

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// BenchmarkKeepCover measures keeping a new cover in a cache that already stores 2,000 within its
// budget, as browsing a large library fills it. It measures the write and what keeping the cache
// within its budget costs.
func BenchmarkKeepCover(b *testing.B) {
	dir := b.TempDir()

	for i := range 2_000 {
		name := filepath.Join(dir, fmt.Sprintf("%064x%s", i, pngExt))
		require.NoError(b, os.WriteFile(name, make([]byte, 4<<10), 0o600))
	}

	cache, err := New(Options{Dir: dir, Budget: 1 << 30, MissTTL: 0, Timeout: 0})
	require.NoError(b, err)

	img := image.NewRGBA(image.Rect(0, 0, 8, 8))

	b.ReportAllocs()

	for i := 0; b.Loop(); i++ {
		name := fmt.Sprintf("new%061x", i)

		cache.keep(name, img)
	}
}
