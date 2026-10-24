// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package notify

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/notify/mocks"
	"github.com/nicholas-fedor/gofi/internal/desktop/sessionbus"
	"github.com/nicholas-fedor/gofi/internal/desktop/sessionbus/sessionbustest"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestRun covers notifications on the bus the environment names: the snapshot at startup shows
// nothing, the next track shows, and Run returns when its context ends.
func TestRun(t *testing.T) {
	address := sessionbustest.Start(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", address)

	svc := startService(t, address)
	states := make(chan playback.State, 1)

	ctrl := mocks.NewMockSubscriber(t)
	ctrl.EXPECT().Subscribe(mock.Anything).RunAndReturn(func(ctx context.Context) (<-chan playback.State, error) {
		// Like the controller, close the subscription once its context ends.
		context.AfterFunc(ctx, func() { close(states) })

		return states, nil
	})

	cfg := mocks.NewMockSettingReader(t)
	cfg.EXPECT().Bool(mock.Anything, settings.NotificationsKey).Return(true, nil)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)

	go func() { done <- Run(ctx, ctrl, cfg, nopLog()) }()

	states <- *queue(playback.StatusPlaying, 1)
	states <- *queue(playback.StatusPlaying, 2)

	assert.Equal(t, "Track 2 · Artist", svc.next(t).summary)

	cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		require.FailNow(t, "Run did not return")
	}
}

// TestRunFailures covers a session without a bus, which Run reports as unreachable so that gofi
// runs on without notifications, and a subscription that fails.
func TestRunFailures(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+t.TempDir()+"/bus")

	err := Run(t.Context(), mocks.NewMockSubscriber(t), mocks.NewMockSettingReader(t), nopLog())
	require.ErrorIs(t, err, sessionbus.ErrUnreachable)

	t.Setenv("DBUS_SESSION_BUS_ADDRESS", sessionbustest.Start(t))

	ctrl := mocks.NewMockSubscriber(t)
	ctrl.EXPECT().Subscribe(mock.Anything).Return(nil, playback.ErrClosed)

	err = Run(t.Context(), ctrl, mocks.NewMockSettingReader(t), nopLog())
	require.ErrorIs(t, err, playback.ErrClosed)
}

// TestProbe covers the doctor's check: a bus with a notification service names it, a bus
// without one says so, and a session without a bus says that.
func TestProbe(t *testing.T) {
	address := sessionbustest.Start(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", address)

	_, err := Probe(t.Context())
	require.ErrorIs(t, err, ErrNoService)

	startService(t, address)

	name, err := Probe(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "fake 1.0", name)

	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+t.TempDir()+"/bus")

	_, err = Probe(t.Context())
	require.ErrorIs(t, err, sessionbus.ErrUnreachable)
}
