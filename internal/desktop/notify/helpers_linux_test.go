// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package notify

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/bustest"
)

// notification is one Notify call the fake service received.
type notification struct {
	hints    map[string]dbus.Variant
	app      string
	icon     string
	summary  string
	body     string
	actions  []string
	replaces uint32
	timeout  int32
}

// fakeService is a notification service on a private bus that records what it is asked to show.
// Its exported methods are its D-Bus methods.
type fakeService struct {
	// got receives each notification.
	got chan notification
	// caps are the capabilities it reports.
	caps []string
	// asked counts the calls of GetCapabilities.
	asked atomic.Int32
	// mu guards nextID and refuse.
	mu sync.Mutex
	// nextID is the ID of the latest notification.
	nextID uint32
	// refuse makes Notify fail.
	refuse bool
}

// setRefuse makes Notify fail, or succeed again.
//
// Parameters:
//   - refuse: whether Notify fails.
func (s *fakeService) setRefuse(refuse bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.refuse = refuse
}

// GetCapabilities reports the fake's capabilities, and counts the call.
//
// Returns:
//   - []string: the capabilities.
//   - *dbus.Error: always nil.
func (s *fakeService) GetCapabilities() ([]string, *dbus.Error) {
	s.asked.Add(1)

	return s.caps, nil
}

// GetServerInformation names the fake.
//
// Returns:
//   - string: the name.
//   - string: the vendor.
//   - string: the version.
//   - string: the spec version.
//   - *dbus.Error: always nil.
func (*fakeService) GetServerInformation() (string, string, string, string, *dbus.Error) {
	return "fake", "gofi tests", "1.0", "1.2", nil
}

// Notify records a notification and returns its ID.
//
// Parameters:
//   - app: the application name.
//   - replaces: the ID of the notification to replace, or 0.
//   - icon: the icon.
//   - summary: the title line.
//   - body: the body.
//   - actions: the actions.
//   - hints: the hints.
//   - timeout: the expiry in milliseconds, or -1.
//
// Returns:
//   - uint32: the notification ID.
//   - *dbus.Error: a failure when the fake refuses.
func (s *fakeService) Notify(
	app string, replaces uint32, icon, summary, body string, actions []string, hints map[string]dbus.Variant,
	timeout int32,
) (uint32, *dbus.Error) {
	s.mu.Lock()
	refuse := s.refuse
	s.nextID++
	id := s.nextID
	s.mu.Unlock()

	if refuse {
		return 0, dbus.NewError("org.freedesktop.DBus.Error.Failed", []any{"refused"})
	}

	s.got <- notification{
		hints: hints, app: app, icon: icon, summary: summary, body: body, actions: actions,
		replaces: replaces, timeout: timeout,
	}

	return id, nil
}

// next waits for the next notification the fake received.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - notification: the notification.
func (s *fakeService) next(t *testing.T) notification {
	t.Helper()

	select {
	case n := <-s.got:
		return n
	case <-time.After(5 * time.Second):
		require.FailNow(t, "no notification")

		return notification{}
	}
}

// startService runs a fake notification service with caps on the bus at address.
//
// Parameters:
//   - t: the test the service belongs to.
//   - address: the bus address.
//   - caps: the capabilities the service reports.
//
// Returns:
//   - *fakeService: the running service.
func startService(t *testing.T, address string, caps ...string) *fakeService {
	t.Helper()

	svc := &fakeService{got: make(chan notification, 16), caps: caps, asked: atomic.Int32{}}
	conn := bustest.Dial(t, address)

	require.NoError(t, conn.Export(svc, servicePath, service))

	reply, err := conn.RequestName(service, dbus.NameFlagDoNotQueue)
	require.NoError(t, err)
	require.Equal(t, dbus.RequestNameReplyPrimaryOwner, reply)

	return svc
}
