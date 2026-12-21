// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package equalizer

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/eq"
	"github.com/nicholas-fedor/gofi/internal/playback/equalizer"
)

// TestWriterOrder covers writes that run out of order, of which one that starts after a later one
// was stored stores nothing, so the last setting the dialog made is the one kept.
func TestWriterOrder(t *testing.T) {
	t.Parallel()

	cfg := newFakeSettings()
	w := newWriter(cfg)
	older := equalizer.Setting{Curve: eq.Curve{Gains: [eq.Bands]float64{1}, Preamp: 0}, On: true}
	newer := equalizer.Setting{Curve: eq.Curve{Gains: [eq.Bands]float64{2}, Preamp: 0}, On: true}

	require.NoError(t, w.store(t.Context(), 2, newer))
	require.NoError(t, w.store(t.Context(), 1, older))
	assert.Equal(t, newer, stored(t, cfg))
}

// TestWrite covers the command a change starts, which stores the setting and reports the failure of
// settings that refuse it.
func TestWrite(t *testing.T) {
	t.Parallel()

	d, cfg := opened(t, flat)
	on := equalizer.Setting{Curve: flat.Curve, On: true}

	assert.Equal(t, writtenMsg{err: nil}, d.write(on)())
	assert.Equal(t, on, stored(t, cfg))

	cfg.refuse = true

	written, ok := d.write(flat)().(writtenMsg)
	require.True(t, ok)
	assert.ErrorIs(t, written.err, errFull)
}
