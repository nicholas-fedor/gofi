// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"path/filepath"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestBoolGate covers a gate that reads its setting, and hears of a change to it but not of a
// change to another setting.
func TestBoolGate(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
		require.NoError(t, err)

		defer func() { _ = st.Close() }()

		s := New(st, Builtin())
		gate := NewBoolGate(s, Tray)
		changes := gate.Changes(t.Context())

		on, err := gate.Enabled(t.Context())
		require.NoError(t, err)
		assert.True(t, on, "the tray shows by default")

		_, err = s.Set(t.Context(), NotificationsKey, []string{"false"})
		require.NoError(t, err)
		synctest.Wait()

		select {
		case <-changes:
			require.FailNow(t, "another setting changed the gate")
		default:
		}

		_, err = s.Set(t.Context(), TrayKey, []string{"false"})
		require.NoError(t, err)
		synctest.Wait()

		select {
		case <-changes:
		default:
			require.FailNow(t, "the gate did not hear of its setting")
		}

		on, err = gate.Enabled(t.Context())
		require.NoError(t, err)
		assert.False(t, on)
	})
}
