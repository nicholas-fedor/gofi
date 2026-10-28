// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// QueueEditor reads and changes the live queue, as the playback controller does.
type QueueEditor interface {
	// State returns the latest playback snapshot.
	State(ctx context.Context) (playback.State, error)
	// Remove deletes the queue entry with id.
	Remove(ctx context.Context, id uint64) error
}

// Registry lists the sources of the running gofi and plays them, as [source.Registry] does.
type Registry interface {
	Registrar
	// Remove drops the source with key, which lists and plays no more.
	Remove(key string)
	// Rename gives the listed source with key the name the sidebar shows.
	Rename(key, name string)
	// SetInSearch records whether a search of every source asks the source with key.
	SetInSearch(key string, on bool)
}

// Manager changes the sources of the running gofi in-process. The running gofi holds the
// instance lock, so the source commands cannot change them while it runs. It changes the same
// records they do, and the live queue in place of the saved one, which the running gofi saves
// over. The work of each kind of source, such as a Subsonic login, lives in that kind's package,
// which builds on the manager.
type Manager struct {
	// registry lists each source added or edited, with its player.
	registry Registry
	// queue is the live queue, which loses the songs of a removed source.
	queue QueueEditor
	// creds holds the secrets store.
	creds *secrets.Holder
	// http sends the requests of the sources added or edited.
	http *http.Client
	// db is the open store.
	db *store.Store
	// cfg is the settings, which keep the music folders in search or leave them out.
	cfg *settings.Settings
	// connector builds the servers added or edited, with the kinds that sign in to them.
	connector Connector
}

// ManagerOptions is what [NewManager] builds the manager from.
type ManagerOptions struct {
	// Registry lists each source added or edited, with its player, and drops each one removed.
	Registry Registry
	// Queue is the live queue, such as the playback controller.
	Queue QueueEditor
	// Creds holds the secrets store.
	Creds *secrets.Holder
	// HTTP sends the requests of the sources added or edited.
	HTTP *http.Client
	// DB is the open store.
	DB *store.Store
	// Settings are the settings.
	Settings *settings.Settings
	// Kinds sign in to the sources of each kind and build their servers, by kind, such as
	// [KindSubsonic].
	Kinds map[string]Kind
}

// nameSuffixStart is the number the second source of a name ends in.
const nameSuffixStart = 2

// The controller is the live queue the manager edits.
var _ QueueEditor = (*playback.Controller)(nil)

// NewManager returns the manager of the running gofi's sources.
//
// Parameters:
//   - opts: the registry, the live queue, the secrets store, the HTTP client, the store, the
//     settings and the kinds.
//
// Returns:
//   - *Manager: the manager.
func NewManager(opts *ManagerOptions) *Manager {
	return &Manager{
		registry: opts.Registry, queue: opts.Queue, creds: opts.Creds, http: opts.HTTP,
		db: opts.DB, cfg: opts.Settings, connector: NewConnector(opts.Kinds),
	}
}

// Accounts lists the sources the user added.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - []Account: the sources, by name.
//   - error: the query failure.
func (m *Manager) Accounts(ctx context.Context) ([]Account, error) {
	return List(ctx, m.db)
}

// ByKey returns the account of the source with key.
//
// Parameters:
//   - ctx: bounds the query.
//   - key: the source's key.
//
// Returns:
//   - Account: the account.
//   - error: [ErrNoAccount], or the query failure.
func (m *Manager) ByKey(ctx context.Context, key string) (Account, error) {
	all, err := List(ctx, m.db)
	if err != nil {
		return Account{}, err
	}

	for i := range all {
		if all[i].Key() == key {
			return all[i], nil
		}
	}

	return Account{}, fmt.Errorf("%w: %s", ErrNoAccount, key)
}

// Client returns the HTTP client the sources added or edited send their requests through.
//
// Returns:
//   - *[http.Client]: the client.
func (m *Manager) Client() *http.Client {
	return m.http
}

// DB returns the open store, which holds the accounts.
//
// Returns:
//   - *store.Store: the store.
func (m *Manager) DB() *store.Store {
	return m.db
}

// Enlist builds the source of an account and lists it in the registry with its player, in place
// of any with its key, as [Connector.Enlist] does.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - creds: the secrets store.
//   - acct: the account.
//
// Returns:
//   - source.Connection: the account's connection, which carries why its server could not be built.
func (m *Manager) Enlist(ctx context.Context, creds secrets.Store, acct *Account) source.Connection {
	return m.connector.Enlist(ctx, creds, acct, m.registry, m.http)
}

// FreeName returns base, or base with the first number from two on that no source has, so a
// second source of the same kind or software gets a name of its own.
//
// Parameters:
//   - ctx: bounds the query.
//   - base: the name to start from.
//
// Returns:
//   - string: a name no source has, ignoring case.
//   - error: the query failure.
func (m *Manager) FreeName(ctx context.Context, base string) (string, error) {
	all, err := List(ctx, m.db)
	if err != nil {
		return "", err
	}

	taken := make(map[string]bool, len(all))
	for i := range all {
		taken[strings.ToLower(all[i].Name)] = true
	}

	name := base
	for n := nameSuffixStart; taken[strings.ToLower(name)]; n++ {
		name = base + "-" + strconv.Itoa(n)
	}

	return name, nil
}

// OpenSecrets returns the secrets store, opening it when startup did not.
//
// Parameters:
//   - ctx: bounds opening the store.
//
// Returns:
//   - secrets.Store: the store.
//   - error: [secrets.ErrNotOpen], or the failure to open the store.
//
//nolint:ireturn // The secrets backend is chosen at run time.
func (m *Manager) OpenSecrets(ctx context.Context) (secrets.Store, error) {
	return m.creds.Open(ctx)
}

// Remove deletes a source's credentials and its record, drops it from the registry, so it lists
// and plays no more, then removes its songs from the live queue, which the running gofi saves. A
// source whose credentials cannot be deleted stays, and so do its songs.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the source's key.
//
// Returns:
//   - error: [secrets.ErrNotOpen] or the failure to open the secrets store, [ErrNoAccount], or the
//     secrets, database or controller failure.
func (m *Manager) Remove(ctx context.Context, key string) error {
	acct, err := m.ByKey(ctx, key)
	if err != nil {
		return err
	}

	// A source with no credentials, such as YouTube with no account or with browser cookies, is
	// removed without the secrets store.
	var creds secrets.Store

	if len(acct.Fields) > 0 {
		creds, err = m.creds.Open(ctx)
		if err != nil {
			return fmt.Errorf("remove %s: %w", key, err)
		}
	}

	err = Remove(ctx, m.db, creds, &acct)
	if err != nil {
		return err
	}

	m.registry.Remove(key)

	return m.forget(ctx, key)
}

// SetInSearch records whether a search of every source asks the music folders, in the
// search.local setting, or a source, in its record and in the registry's listing of it. Nothing
// reaches a server or the secrets store.
//
// Parameters:
//   - ctx: bounds the write.
//   - key: [source.LocalKey] for the music folders, or the source's key.
//   - on: whether the source is in search.
//
// Returns:
//   - error: [ErrNoAccount], or the settings or database failure.
func (m *Manager) SetInSearch(ctx context.Context, key string, on bool) error {
	if key == source.LocalKey {
		_, err := m.cfg.Set(ctx, settings.SearchLocalKey, []string{strconv.FormatBool(on)})
		if err != nil {
			return fmt.Errorf("set %s in search: %w", key, err)
		}

		return nil
	}

	acct, err := m.ByKey(ctx, key)
	if err != nil {
		return err
	}

	err = SetInSearch(ctx, m.db, acct.ID, on)
	if err != nil {
		return err
	}

	m.registry.SetInSearch(key, on)

	return nil
}

// forget removes a source's songs from the live queue. The current song goes last, so playback
// moves on to a song of another source rather than to the next of the removed source's. A song
// already gone from the queue is skipped.
//
// Parameters:
//   - ctx: bounds the controller calls.
//   - key: the source's key.
//
// Returns:
//   - error: the controller failure.
func (m *Manager) forget(ctx context.Context, key string) error {
	st, err := m.queue.State(ctx)
	if err != nil {
		return fmt.Errorf("remove %s songs from the queue: %w", key, err)
	}

	ids := make([]uint64, 0, len(st.Queue))
	current := false

	for i := range st.Queue {
		entry := &st.Queue[i]

		switch {
		case entry.Item.Source != key:
			continue
		case entry.ID == st.Current:
			current = true
		default:
			ids = append(ids, entry.ID)
		}
	}

	if current {
		ids = append(ids, st.Current)
	}

	for _, id := range ids {
		err = m.queue.Remove(ctx, id)
		if err != nil && !errors.Is(err, playback.ErrNotFound) {
			return fmt.Errorf("remove %s songs from the queue: %w", key, err)
		}
	}

	return nil
}
