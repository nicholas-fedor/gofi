// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// failingSettings fails the read of one key.
type failingSettings struct {
	// fakeSettings answers the other keys.
	*fakeSettings

	// key is the key whose read fails.
	key string
}

// Bool fails for the failing key.
func (s failingSettings) Bool(ctx context.Context, key string) (bool, error) {
	if key == s.key {
		return false, errFake
	}

	return s.fakeSettings.Bool(ctx, key)
}

// Int fails for the failing key.
func (s failingSettings) Int(ctx context.Context, key string) (int, error) {
	if key == s.key {
		return 0, errFake
	}

	return s.fakeSettings.Int(ctx, key)
}

// Paths fails for the failing key.
func (s failingSettings) Paths(ctx context.Context, key string) ([]string, error) {
	if key == s.key {
		return nil, errFake
	}

	return s.fakeSettings.Paths(ctx, key)
}

// TestReadPlan covers reading the library settings: the folders, the watch and the minutes
// between checks, at least one, and the failure of each read, which names the setting.
func TestReadPlan(t *testing.T) {
	t.Parallel()

	cfg := &fakeSettings{roots: []string{"/a"}, poll: 0, watch: true}

	got, err := readPlan(t.Context(), cfg)
	require.NoError(t, err)
	assert.Equal(t, plan{roots: []string{"/a"}, poll: time.Minute, watch: true}, got, "at least a minute")

	for _, key := range []string{pathsKey, watchKey, pollKey} {
		_, err = readPlan(t.Context(), failingSettings{fakeSettings: cfg, key: key})
		require.ErrorIs(t, err, errFake)
		assert.Contains(t, err.Error(), key)
	}
}

// TestStatus covers how the folders are said to be kept current: nothing while watching is
// off or there is no folder, checked on a timer while any folder is, and watched otherwise.
func TestStatus(t *testing.T) {
	t.Parallel()

	l := newLoop(newRig(nil).watcher, nil)

	assert.Equal(t, Status{PollEvery: 0, Watching: false}, l.status())

	l.plan = plan{roots: []string{"/a", "/b"}, poll: minutes(15), watch: false}
	assert.Equal(t, Status{PollEvery: 0, Watching: false}, l.status())

	l.plan.watch = true
	assert.Equal(t, Status{PollEvery: 0, Watching: true}, l.status())

	l.polled["/b"] = true
	assert.Equal(t, Status{PollEvery: minutes(15), Watching: false}, l.status())
}
