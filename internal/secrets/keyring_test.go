// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"
)

// fakeKeyring is an in-memory OS keyring that can fail or hang.
type fakeKeyring struct {
	// entries holds the values by service and user.
	entries map[string]string
	// fail is returned by every call when set.
	fail error
	// hang blocks every call until it is closed, when set.
	hang chan struct{}
	// mu guards entries.
	mu sync.Mutex
}

// newFakeKeyring returns an empty fake keyring.
//
// Returns:
//   - *fakeKeyring: the keyring.
func newFakeKeyring() *fakeKeyring {
	return &fakeKeyring{entries: map[string]string{}, fail: nil, hang: nil, mu: sync.Mutex{}}
}

// Delete removes an entry.
//
// Parameters:
//   - svc: the service.
//   - user: the entry name.
//
// Returns:
//   - error: the injected failure, or [keyring.ErrNotFound].
func (k *fakeKeyring) Delete(svc, user string) error {
	err := k.wait()
	if err != nil {
		return err
	}

	k.mu.Lock()
	defer k.mu.Unlock()

	if _, ok := k.entries[svc+"/"+user]; !ok {
		return keyring.ErrNotFound
	}

	delete(k.entries, svc+"/"+user)

	return nil
}

// Get reads an entry.
//
// Parameters:
//   - svc: the service.
//   - user: the entry name.
//
// Returns:
//   - string: the value.
//   - error: the injected failure, or [keyring.ErrNotFound].
func (k *fakeKeyring) Get(svc, user string) (string, error) {
	err := k.wait()
	if err != nil {
		return "", err
	}

	k.mu.Lock()
	defer k.mu.Unlock()

	value, ok := k.entries[svc+"/"+user]
	if !ok {
		return "", keyring.ErrNotFound
	}

	return value, nil
}

// Set writes an entry.
//
// Parameters:
//   - svc: the service.
//   - user: the entry name.
//   - password: the value.
//
// Returns:
//   - error: the injected failure.
func (k *fakeKeyring) Set(svc, user, password string) error {
	err := k.wait()
	if err != nil {
		return err
	}

	k.mu.Lock()
	defer k.mu.Unlock()

	k.entries[svc+"/"+user] = password

	return nil
}

// wait blocks while the keyring hangs and returns the injected failure.
//
// Returns:
//   - error: the injected failure, or nil.
func (k *fakeKeyring) wait() error {
	if k.hang != nil {
		<-k.hang
	}

	return k.fail
}

// TestKeyringRoundTrip covers storing, reading and deleting items under gofi's service, one
// keyring entry an item. It also covers deleting a missing item succeeding.
func TestKeyringRoundTrip(t *testing.T) {
	t.Parallel()

	os := newFakeKeyring()
	store := keyringWith(os, 0)
	ctx := t.Context()

	require.NoError(t, store.Check(ctx))
	require.NoError(t, store.Set(ctx, map[string]Secret{"source/1/token": New("abc"), "source/1/salt": New("s")}))
	assert.Equal(t, map[string]string{"gofi/source/1/token": "abc", "gofi/source/1/salt": "s"}, os.entries)

	got, err := store.Get(ctx, "source/1/token")
	require.NoError(t, err)
	assert.Equal(t, "abc", got.Reveal())

	require.NoError(t, store.Delete(ctx, "source/1/token", "source/1/salt"))
	require.NoError(t, store.Delete(ctx, "source/1/token"), "deleting twice is fine")
	assert.Empty(t, os.entries)

	_, err = store.Get(ctx, "source/1/token")
	require.ErrorIs(t, err, ErrNotFound)
}

// TestKeyringFailures covers bad names, a keyring that refuses or rejects a large value, and a
// keyring that never answers, which fails at the timeout. A write with one bad name among good
// ones stores none.
func TestKeyringFailures(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	os := newFakeKeyring()
	store := keyringWith(os, time.Second)

	_, err := store.Get(ctx, "Bad Name")
	require.ErrorIs(t, err, ErrBadItem)
	require.ErrorIs(t, store.Set(ctx, map[string]Secret{"Bad Name": New("x"), "good": New("y")}), ErrBadItem)
	require.ErrorIs(t, store.Delete(ctx, "good", "Bad Name"), ErrBadItem)
	assert.Empty(t, os.entries, "a write with a bad name stores nothing")

	os.fail = keyring.ErrSetDataTooBig
	require.ErrorIs(t, store.Set(ctx, map[string]Secret{"a": New("x")}), ErrTooLarge)

	os.fail = errFake
	require.ErrorIs(t, store.Check(ctx), ErrUnavailable)
	require.ErrorIs(t, store.Delete(ctx, "a"), ErrUnavailable)

	synctest.Test(t, func(t *testing.T) {
		hung := newFakeKeyring()
		hung.hang = make(chan struct{})
		slow := keyringWith(hung, time.Second)

		_, err := slow.Get(t.Context(), "a")
		require.ErrorIs(t, err, ErrUnavailable)

		close(hung.hang)
	})
}

// TestNewKeyring covers the OS keyring store defaulting its timeout.
func TestNewKeyring(t *testing.T) {
	t.Parallel()

	assert.Equal(t, DefaultTimeout, NewKeyring(0).timeout)
	assert.Equal(t, time.Minute, NewKeyring(time.Minute).timeout)
}
