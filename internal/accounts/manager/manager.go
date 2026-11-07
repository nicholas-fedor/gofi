// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package manager

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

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
// instance lock, so the source commands cannot change them while it runs. Manager changes the
// same records they do. It tells of each source it removes, so the running gofi can drop the
// source's songs from its live queue. The work of each kind of source, such as a Subsonic login, lives in that kind's
// package, which builds on the manager.
type Manager struct {
	// registry lists each source added or edited, with its player.
	registry Registry
	// removed is told the key of each source removed, or is nil.
	removed func(ctx context.Context, key string) error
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

// Options is what [New] builds the manager from.
type Options struct {
	// Registry lists each source added or edited, with its player, and drops each one removed.
	Registry Registry
	// Removed is told the key of each source removed, after the registry drops it, or is nil. The
	// running gofi passes its playback controller's RemoveSource, which drops the source's songs
	// from the live queue.
	Removed func(ctx context.Context, key string) error
	// Creds holds the secrets store.
	Creds *secrets.Holder
	// HTTP sends the requests of the sources added or edited.
	HTTP *http.Client
	// DB is the open store.
	DB *store.Store
	// Settings are the settings.
	Settings *settings.Settings
	// Kinds sign in to the sources of each kind and build their servers, by kind, such as
	// [accounts.KindSubsonic].
	Kinds map[string]accounts.Kind
}

// nameSuffixStart is the number the second source of a name ends in.
const nameSuffixStart = 2

// New returns the manager of the running gofi's sources.
//
// Parameters:
//   - opts: the registry, what is told of each removal, the secrets store, the HTTP client, the
//     store, the settings and the kinds.
//
// Returns:
//   - *Manager: the manager.
func New(opts *Options) *Manager {
	return &Manager{
		registry: opts.Registry, removed: opts.Removed, creds: opts.Creds, http: opts.HTTP,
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
func (m *Manager) Accounts(ctx context.Context) ([]accounts.Account, error) {
	return accounts.List(ctx, m.db) //nolint:wrapcheck // accounts errors already say what failed.
}

// ByKey returns the account of the source with key.
//
// Parameters:
//   - ctx: bounds the query.
//   - key: the source's key.
//
// Returns:
//   - Account: the account.
//   - error: [accounts.ErrNoAccount], or the query failure.
func (m *Manager) ByKey(ctx context.Context, key string) (accounts.Account, error) {
	all, err := accounts.List(ctx, m.db)
	if err != nil {
		return accounts.Account{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	for i := range all {
		if all[i].Key() == key {
			return all[i], nil
		}
	}

	return accounts.Account{}, fmt.Errorf("%w: %s", accounts.ErrNoAccount, key)
}

// CheckNew refuses what cannot be added before anything is asked, and returns the name a new
// source of kind takes. It is an add's first call. It refuses a kind that is not ready to add,
// such as YouTube on a computer without yt-dlp. Then it refuses a name the user typed when no
// source may take it or another source has it in any case. With no name typed, a kind with a name
// of its own gives it, or a free variant of it, such as YouTube-2, once a source has it. Any other
// kind's source is named after what its sign-in finds.
//
// Parameters:
//   - ctx: bounds the check and the query.
//   - kind: the source's kind, such as [accounts.KindYouTube].
//   - name: the name the user typed, or "".
//
// Returns:
//   - string: the name, or "" for a source [Manager.Add] names after its sign-in.
//   - error: [ErrUnknownKind], the kind's refusal that it is not ready, [accounts.ErrBadName],
//     [accounts.ErrReservedName], [accounts.ErrExists], or the query failure.
func (m *Manager) CheckNew(ctx context.Context, kind, name string) (string, error) {
	signer, err := m.kind(kind)
	if err != nil {
		return "", err
	}

	err = signer.Ready(ctx)
	if err != nil {
		return "", err //nolint:wrapcheck // The kind's refusal says what is missing.
	}

	return m.newName(ctx, signer, name)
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

// Declaration returns what a kind of source tells the frontends of itself.
//
// Parameters:
//   - kind: the kind, such as [accounts.KindSubsonic].
//
// Returns:
//   - accounts.Declaration: the declaration.
//   - error: [ErrUnknownKind] for a kind the manager was not given.
func (m *Manager) Declaration(kind string) (accounts.Declaration, error) {
	signer, err := m.kind(kind)
	if err != nil {
		return accounts.Declaration{}, err
	}

	return signer.Declaration(), nil
}

// Enlist builds the source of an account and lists it in the registry with its player, as
// [Connector.Enlist] does. The source takes the place of any with its key.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - creds: the secrets store.
//   - acct: the account.
//
// Returns:
//   - source.Connection: the account's connection, which carries why its server could not be built.
func (m *Manager) Enlist(ctx context.Context, creds secrets.Store, acct *accounts.Account) source.Connection {
	return m.connector.Enlist(ctx, creds, acct, m.registry, m.http)
}

// FreeName returns base, or base with the first number from two on that no source has. A second
// source of the same kind or software then gets a name of its own.
//
// Parameters:
//   - ctx: bounds the query.
//   - base: the name to start from.
//
// Returns:
//   - string: a name no source has, ignoring case.
//   - error: the query failure.
func (m *Manager) FreeName(ctx context.Context, base string) (string, error) {
	all, err := accounts.List(ctx, m.db)
	if err != nil {
		return "", err //nolint:wrapcheck // accounts errors already say what failed.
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

// MethodOf returns the sign-in method an account signs in with, as its kind reads it from the
// credential fields the account records.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - string: the method, or "" for a kind that does not tell its methods apart or that the
//     manager was not given.
func (m *Manager) MethodOf(acct *accounts.Account) string {
	signer, err := m.kind(acct.Kind)
	if err != nil {
		return ""
	}

	return signer.MethodOf(acct)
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

// Remove deletes a source's credentials and its record. It drops the source from the registry, so
// it lists and plays no more. Then it tells of the removal, which in the running gofi removes
// the source's songs from the live queue. A source whose credentials cannot be deleted stays,
// and so do its songs.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the source's key.
//
// Returns:
//   - error: [secrets.ErrNotOpen] or the failure to open the secrets store, [accounts.ErrNoAccount], or the
//     secrets, database or removal hook's failure.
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

	err = accounts.Remove(ctx, m.db, creds, &acct)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	m.registry.Remove(key)

	if m.removed == nil {
		return nil
	}

	err = m.removed(ctx, key)
	if err != nil {
		return fmt.Errorf("remove %s: %w", key, err)
	}

	return nil
}

// SetInSearch records whether a search of every source asks the music folders or a source. The
// music folders' choice goes in the search.local setting. A source's goes in its record and in
// the registry's listing of it. Nothing reaches a server or the secrets store.
//
// Parameters:
//   - ctx: bounds the write.
//   - key: [source.LocalKey] for the music folders, or the source's key.
//   - on: whether the source is in search.
//
// Returns:
//   - error: [accounts.ErrNoAccount], or the settings or database failure.
func (m *Manager) SetInSearch(ctx context.Context, key string, on bool) error {
	if key == source.LocalKey {
		return setLocalInSearch(ctx, m.cfg, on)
	}

	acct, err := m.ByKey(ctx, key)
	if err != nil {
		return err
	}

	err = accounts.SetInSearch(ctx, m.db, acct.ID, on)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	m.registry.SetInSearch(key, on)

	return nil
}

// newName returns the name a new source of kind takes, as [Manager.CheckNew] describes it.
//
// Parameters:
//   - ctx: bounds the query.
//   - kind: the source's kind.
//   - name: the name the user typed, or "".
//
// Returns:
//   - string: the name, or "" for a source named after its sign-in.
//   - error: [accounts.ErrBadName], [accounts.ErrReservedName], [accounts.ErrExists], or the
//     query failure.
func (m *Manager) newName(ctx context.Context, kind accounts.Kind, name string) (string, error) {
	if name == "" {
		own := kind.Declaration().DefaultName
		if own == "" {
			return "", nil
		}

		return m.FreeName(ctx, own)
	}

	err := accounts.CheckName(name)
	if err != nil {
		return "", err //nolint:wrapcheck // accounts errors already say what failed.
	}

	_, err = accounts.Find(ctx, m.db, name)

	switch {
	case err == nil:
		return "", fmt.Errorf("%w: %s", accounts.ErrExists, name)
	case errors.Is(err, accounts.ErrNoAccount):
		return name, nil
	default:
		return "", err //nolint:wrapcheck // accounts errors already say what failed.
	}
}
