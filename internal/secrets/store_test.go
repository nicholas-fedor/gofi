// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// commitFunc is a commit in the tests. It can end the context and break the fake keyring.
type commitFunc func(ctx context.Context, cancel context.CancelFunc, os *fakeKeyring) error

// errCommit is the failure of a commit in the tests.
var errCommit = errors.New("commit failed")

// TestItem covers item names for source fields and the item names and value sizes the item check
// refuses.
func TestItem(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "source/3/token", Item(3, "token"))
	require.NoError(t, checkItem(Item(3, "token"), New("x")))

	for _, bad := range []string{"", "Source/1", "source//1", "source/1/", "a b", "../x"} {
		require.ErrorIs(t, checkItem(bad, Secret{}), errBadItem, bad)
	}

	require.NoError(t, checkItem("x", New(strings.Repeat("a", maxValue))))
	require.ErrorIs(t, checkItem("x", New(strings.Repeat("a", maxValue+1))), errTooLarge)
}

// TestReplace covers storing items with the write they belong with:
//   - a commit that succeeds keeps the new values.
//   - a commit that fails puts back the earlier values and removes the items that held none.
//   - a commit that fails as its context ends puts them back even so.
//   - a keyring that fails the put back keeps the new values and says so.
//   - a store that fails runs no commit and changes nothing.
func TestReplace(t *testing.T) {
	t.Parallel()

	earlier := map[string]string{"gofi/scrobble/lastfm/api-key": "old-key", "gofi/other": "kept"}
	replaced := map[string]string{
		"gofi/scrobble/lastfm/api-key": "key", "gofi/scrobble/lastfm/session": "session", "gofi/other": "kept",
	}
	items := map[string]Secret{"scrobble/lastfm/api-key": New("key"), "scrobble/lastfm/session": New("session")}

	tests := []struct {
		wantErr   error
		commit    commitFunc
		want      map[string]string
		name      string
		stuck     string
		down      bool
		committed bool
	}{
		{
			name:   "commit succeeds",
			commit: func(context.Context, context.CancelFunc, *fakeKeyring) error { return nil },
			want:   replaced, wantErr: nil, stuck: "", down: false, committed: true,
		},
		{
			name:   "commit fails",
			commit: func(context.Context, context.CancelFunc, *fakeKeyring) error { return errCommit },
			want:   earlier, wantErr: errCommit, stuck: "", down: false, committed: true,
		},
		{
			name: "commit canceled",
			commit: func(ctx context.Context, cancel context.CancelFunc, _ *fakeKeyring) error {
				cancel()

				return ctx.Err()
			},
			want: earlier, wantErr: context.Canceled, stuck: "", down: false, committed: true,
		},
		{
			name: "put back fails",
			commit: func(_ context.Context, _ context.CancelFunc, os *fakeKeyring) error {
				os.fail = errFake

				return errCommit
			},
			want: replaced, wantErr: errCommit, stuck: "put back", down: false, committed: true,
		},
		{
			name:   "store down",
			commit: func(context.Context, context.CancelFunc, *fakeKeyring) error { return nil },
			want:   earlier, wantErr: ErrUnavailable, stuck: "", down: true, committed: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			os := newFakeKeyring()
			maps.Copy(os.entries, earlier)

			if tt.down {
				os.fail = errFake
			}

			committed := false

			err := Replace(ctx, keyringWith(os, 0), items, func(ctx context.Context) error {
				committed = true

				return tt.commit(ctx, cancel, os)
			})

			if tt.wantErr == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, tt.wantErr)
			}

			if tt.stuck != "" {
				assert.Contains(t, err.Error(), tt.stuck)
			}

			assert.Equal(t, tt.committed, committed)
			assert.Equal(t, tt.want, os.entries)
		})
	}
}

// TestReplaceNothing covers a write of no items, which runs the commit alone and never reaches
// the store, so the store may be nil.
func TestReplaceNothing(t *testing.T) {
	t.Parallel()

	committed := false

	require.NoError(t, Replace(t.Context(), nil, nil, func(context.Context) error {
		committed = true

		return nil
	}))
	assert.True(t, committed)
	require.ErrorIs(t, Replace(t.Context(), nil, nil, func(context.Context) error { return errCommit }), errCommit)
}
