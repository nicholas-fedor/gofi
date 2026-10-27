// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"errors"
	"fmt"
	"maps"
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

// Manager changes the sources of the running gofi in-process. The running gofi holds the
// instance lock, so the source commands cannot change them while it runs. It changes the same
// records they do, and the live queue in place of the saved one, which the running gofi saves
// over. The work of each kind of source, such as a Subsonic login, lives in that kind's package,
// which builds on the manager.
type Manager struct {
	// registry receives the playback source of each source added or edited.
	registry Registrar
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
	// connector builds the servers added or edited.
	connector Connector
	// kinds sign in to the sources of each kind, by kind.
	kinds map[string]Kind
}

// ManagerOptions is what [NewManager] builds the manager from.
type ManagerOptions struct {
	// Registry receives the playback source of each source added or edited.
	Registry Registrar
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
	// Connector builds the servers added or edited.
	Connector Connector
	// Kinds sign in to the sources of each kind, by kind, such as [KindSubsonic].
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
//     settings, the connector and the kinds.
//
// Returns:
//   - *Manager: the manager.
func NewManager(opts *ManagerOptions) *Manager {
	return &Manager{
		registry: opts.Registry, queue: opts.Queue, creds: opts.Creds, http: opts.HTTP,
		db: opts.DB, cfg: opts.Settings, connector: opts.Connector, kinds: maps.Clone(opts.Kinds),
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

// Enlist builds the server of an account and registers its playback source in place of any
// there, as [Connector.Enlist] does.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - creds: the secrets store.
//   - acct: the account.
//
// Returns:
//   - Connection: the account's connection, which carries why its server could not be built.
func (m *Manager) Enlist(ctx context.Context, creds secrets.Store, acct *Account) Connection {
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

// Register registers the player of a source that is no server, such as YouTube, under key, in
// place of any there.
//
// Parameters:
//   - key: the source's key.
//   - player: the source's player.
func (m *Manager) Register(key string, player source.Player) {
	m.registry.Register(key, player)
}

// Remove deletes a source's credentials and its record, then its songs from the live queue,
// which the running gofi saves. A source whose credentials cannot be deleted stays, and so do
// its songs.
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

	return m.forget(ctx, key)
}

// SetInSearch records whether a search of every source asks the music folders or a source.
// Nothing reaches a server or the secrets store.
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

	return SetInSearch(ctx, m.db, acct.ID, on)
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
