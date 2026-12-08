// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"context"
	"maps"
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
	// refusal is the error the refused entry's Set fails with.
	refusal error
	// refuse names the entry whose Set fails, when set.
	refuse string
	// refusals counts how many more Sets of the refused entry fail.
	refusals int
	// mu guards entries.
	mu sync.Mutex
}

// cancelingKeyring is a fake keyring that ends a context as one entry is set.
type cancelingKeyring struct {
	*fakeKeyring

	// cancel ends the context.
	cancel context.CancelFunc
	// entry names the entry whose Set ends the context.
	entry string
}

// newFakeKeyring returns an empty fake keyring.
//
// Returns:
//   - *fakeKeyring: the keyring.
func newFakeKeyring() *fakeKeyring {
	return &fakeKeyring{
		entries: map[string]string{}, fail: nil, hang: nil, refusal: nil, refuse: "", refusals: 0, mu: sync.Mutex{},
	}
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
//   - error: the injected failure, or the refusal while the refused entry has refusals left.
func (k *fakeKeyring) Set(svc, user, password string) error {
	err := k.wait()
	if err != nil {
		return err
	}

	k.mu.Lock()
	defer k.mu.Unlock()

	if user == k.refuse && k.refusals > 0 {
		k.refusals--

		return k.refusal
	}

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

// Set ends the context when it sets the entry, then sets it as the fake keyring does.
//
// Parameters:
//   - svc: the service.
//   - user: the entry name.
//   - password: the value.
//
// Returns:
//   - error: the fake keyring's failure.
func (k cancelingKeyring) Set(svc, user, password string) error {
	if user == k.entry {
		k.cancel()
	}

	return k.fakeKeyring.Set(svc, user, password)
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

// TestKeyringFailures covers bad names and a keyring that refuses or rejects a large value. It
// also covers a keyring that never answers, which fails at the timeout. A write with one bad
// name among good ones stores none.
func TestKeyringFailures(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	os := newFakeKeyring()
	store := keyringWith(os, time.Second)

	_, err := store.Get(ctx, "Bad Name")
	require.ErrorIs(t, err, errBadItem)
	require.ErrorIs(t, store.Set(ctx, map[string]Secret{"Bad Name": New("x"), "good": New("y")}), errBadItem)
	require.ErrorIs(t, store.Delete(ctx, "good", "Bad Name"), errBadItem)
	assert.Empty(t, os.entries, "a write with a bad name stores nothing")

	os.refuse, os.refusals, os.refusal = "a", 1, keyring.ErrSetDataTooBig
	require.ErrorIs(t, store.Set(ctx, map[string]Secret{"a": New("x")}), errTooLarge)
	assert.Empty(t, os.entries, "a refused write stores nothing")

	os.fail = errFake
	require.ErrorIs(t, store.Set(ctx, map[string]Secret{"a": New("x")}), ErrUnavailable, "the read before it fails")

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

// TestKeyringSetFailsPartway covers a write the keyring refuses after it stored some of the
// items. Each item it reached is put back as it was: an item with no earlier value is removed,
// and an item with one holds it again. A keyring that also refuses to put an item back says so,
// and the items it could put back are.
func TestKeyringSetFailsPartway(t *testing.T) {
	t.Parallel()

	replaced := map[string]string{
		"gofi/scrobble/lastfm/api-key": "old-key", "gofi/scrobble/lastfm/secret": "old-secret",
		"gofi/scrobble/lastfm/session": "old-session",
	}

	tests := []struct {
		name     string
		earlier  map[string]string
		refusals int
		stuck    string
	}{
		{name: "new items", earlier: map[string]string{}, refusals: 1, stuck: ""},
		{name: "replaced items", earlier: replaced, refusals: 1, stuck: ""},
		{name: "a refused put back", earlier: replaced, refusals: 2, stuck: "put back scrobble/lastfm/session"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			os := newFakeKeyring()
			maps.Copy(os.entries, tt.earlier)
			os.refuse, os.refusals, os.refusal = "scrobble/lastfm/session", tt.refusals, errFake

			err := keyringWith(os, 0).Set(t.Context(), map[string]Secret{
				"scrobble/lastfm/api-key": New("key"), "scrobble/lastfm/secret": New("secret"),
				"scrobble/lastfm/session": New("session"),
			})
			require.ErrorIs(t, err, ErrUnavailable)
			assert.Equal(t, tt.earlier, os.entries)

			if tt.stuck == "" {
				assert.NotContains(t, err.Error(), "put back")
			} else {
				assert.Contains(t, err.Error(), tt.stuck)
			}
		})
	}
}

// TestKeyringSetCanceled covers a write whose context ends partway. The items it stored are
// put back even so.
func TestKeyringSetCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	os := newFakeKeyring()
	os.refuse, os.refusals, os.refusal = "b", 1, errFake

	store := keyringWith(cancelingKeyring{fakeKeyring: os, entry: "b", cancel: cancel}, 0)
	require.ErrorIs(t, store.Set(ctx, map[string]Secret{"a": New("x"), "b": New("y")}), ErrUnavailable)
	assert.Empty(t, os.entries)
}

// TestNewKeyring covers the OS keyring store defaulting its timeout.
func TestNewKeyring(t *testing.T) {
	t.Parallel()

	assert.Equal(t, DefaultTimeout, NewKeyring(0).timeout)
	assert.Equal(t, time.Minute, NewKeyring(time.Minute).timeout)
}
