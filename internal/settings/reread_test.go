// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

const (
	// levelKey is the setting these tests follow.
	levelKey = "audio.level"
	// breakReads makes every read of the settings fail.
	breakReads = "ALTER TABLE settings RENAME TO away"
	// mendReads makes the reads work again.
	mendReads = "ALTER TABLE away RENAME TO settings"
)

// TestRereadWatch covers following a setting while the database cannot be read. The setting is read
// again after 5 seconds, and then after twice the wait before, up to 5 minutes, until a read works.
func TestRereadWatch(t *testing.T) {
	t.Parallel()

	// attempt is one reading the watch delivered.
	type attempt struct {
		// at is how long after the start it came.
		at time.Duration
		// failed reports whether the read failed.
		failed bool
	}

	synctest.Test(t, func(t *testing.T) {
		s, st := newSettings(t)
		storetest.Exec(t, st, breakReads)

		var attempts []attempt

		start := time.Now()

		go func() {
			for reading := range Watch(t.Context(), s, Key[int]{name: levelKey}) {
				attempts = append(attempts, attempt{at: time.Since(start), failed: reading.Err != nil})
			}
		}()

		synctest.Sleep(16 * time.Minute)
		storetest.Exec(t, st, mendReads)
		synctest.Sleep(time.Hour)

		assert.Equal(t, []attempt{
			{0, true},
			{5 * time.Second, true},
			{15 * time.Second, true},
			{35 * time.Second, true},
			{75 * time.Second, true},
			{155 * time.Second, true},
			{315 * time.Second, true},
			{615 * time.Second, true},
			{915 * time.Second, true},
			{1215 * time.Second, false},
		}, attempts)
	})
}

// TestRereadStartsOver covers the database failing a second time, a minute after it could be read
// again. The first wait is 5 seconds again. That holds after every setting failed at once and only
// the followed one was read since.
func TestRereadStartsOver(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// fail reads settings and returns the failure.
		fail func(ctx context.Context, s *Settings) error
		// name names the case.
		name string
	}{
		{name: "the setting failed", fail: func(ctx context.Context, s *Settings) error {
			_, err := s.Get(ctx, levelKey)

			return err
		}},
		{name: "every setting failed", fail: func(ctx context.Context, s *Settings) error {
			_, err := s.List(ctx)

			return err
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				s, st := newSettings(t)
				changes := s.Changes(t.Context(), levelKey)

				for range 2 {
					storetest.Exec(t, st, breakReads)

					for _, wait := range []time.Duration{5 * time.Second, 10 * time.Second} {
						require.Error(t, tt.fail(t.Context(), s))

						synctest.Sleep(wait - time.Nanosecond)
						assert.False(t, pending(changes), "before %s", wait)

						synctest.Sleep(time.Nanosecond)
						assert.True(t, pending(changes), "after %s", wait)
					}

					storetest.Exec(t, st, mendReads)

					_, err := s.Get(t.Context(), levelKey)
					require.NoError(t, err)
					synctest.Sleep(time.Minute)
				}
			})
		})
	}
}

// TestRereadOneFails covers one setting that cannot be read while the others can. Its wait still
// doubles each time.
func TestRereadOneFails(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		s, _ := newSettings(t)
		changes := s.Changes(t.Context(), levelKey)

		for _, wait := range []time.Duration{5 * time.Second, 10 * time.Second, 20 * time.Second} {
			_, err := s.Get(t.Context(), "ui.theme")
			require.NoError(t, err)

			s.unread(t.Context(), levelKey)

			synctest.Sleep(wait - time.Nanosecond)
			assert.False(t, pending(changes), "before %s", wait)

			synctest.Sleep(time.Nanosecond)
			assert.True(t, pending(changes), "after %s", wait)
		}
	})
}

// TestRereadShared covers settings that fail while a wait runs. They join it, so a follower of them
// all hears once. A read that works during the wait does not end it, since the followers whose reads
// failed still wait.
func TestRereadShared(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		s, st := newSettings(t)
		level, theme, every := s.Changes(t.Context(), levelKey), s.Changes(t.Context(), "ui.theme"), s.Changes(t.Context())

		storetest.Exec(t, st, breakReads)

		for _, key := range []string{levelKey, "ui.theme", levelKey} {
			_, err := s.Get(t.Context(), key)
			require.Error(t, err)
			synctest.Sleep(time.Second)
		}

		storetest.Exec(t, st, mendReads)

		_, err := s.Get(t.Context(), levelKey)
		require.NoError(t, err)

		synctest.Sleep(2 * time.Second)

		for _, changes := range []<-chan struct{}{level, theme, every} {
			assert.True(t, pending(changes))
		}

		synctest.Sleep(time.Hour)

		for _, changes := range []<-chan struct{}{level, theme, every} {
			assert.False(t, pending(changes))
		}
	})
}

// TestRereadFollowers covers which failed reads the followers of a setting hear of.
func TestRereadFollowers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// read reads settings and returns the failure.
		read func(ctx context.Context, s *Settings) error
		// name names the case.
		name string
		// heard reports whether the follower hears of the failure.
		heard bool
	}{
		{name: "the setting", heard: true, read: func(ctx context.Context, s *Settings) error {
			_, err := s.Get(ctx, levelKey)

			return err
		}},
		{name: "every setting", heard: true, read: func(ctx context.Context, s *Settings) error {
			_, err := s.List(ctx)

			return err
		}},
		{name: "another setting", heard: false, read: func(ctx context.Context, s *Settings) error {
			_, err := s.Get(ctx, "ui.theme")

			return err
		}},
		{name: "a setting there is none of", heard: false, read: func(ctx context.Context, s *Settings) error {
			_, err := s.Get(ctx, "audio.none")

			return err
		}},
		{name: "a read that was canceled", heard: false, read: func(ctx context.Context, s *Settings) error {
			ctx, cancel := context.WithCancel(ctx)
			cancel()

			_, err := s.Get(ctx, levelKey)

			return err
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				s, st := newSettings(t)
				changes := s.Changes(t.Context(), levelKey)

				storetest.Exec(t, st, breakReads)
				require.Error(t, tt.read(t.Context(), s))

				synctest.Sleep(time.Hour)
				assert.Equal(t, tt.heard, pending(changes))
			})
		})
	}
}
