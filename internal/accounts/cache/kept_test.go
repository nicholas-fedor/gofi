// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// errKeptFetch is a fetch that fails.
var errKeptFetch = errors.New("server down")

// TestKept covers a kept lookup:
//   - the first Load fetches, and later Loads answer from what was kept.
//   - a failed fetch keeps nothing, and the next Load fetches again.
//   - the value expires after 10 minutes.
//   - Forget drops it.
func TestKept(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var kept Kept[[]string]

		fetches := 0
		fetch := func(context.Context) ([]string, error) {
			fetches++

			return []string{"Music"}, nil
		}

		failing := func(context.Context) ([]string, error) { return nil, errKeptFetch }

		_, err := kept.Load(t.Context(), failing)
		require.ErrorIs(t, err, errKeptFetch)

		value, err := kept.Load(t.Context(), fetch)
		require.NoError(t, err)
		assert.Equal(t, []string{"Music"}, value)

		_, err = kept.Load(t.Context(), fetch)
		require.NoError(t, err)
		assert.Equal(t, 1, fetches, "the kept value answers")

		time.Sleep(DefaultTTL)

		_, err = kept.Load(t.Context(), fetch)
		require.NoError(t, err)
		assert.Equal(t, 2, fetches, "an expired value is fetched again")

		kept.Forget()

		_, err = kept.Load(t.Context(), fetch)
		require.NoError(t, err)
		assert.Equal(t, 3, fetches, "a forgotten value is fetched again")
	})
}
