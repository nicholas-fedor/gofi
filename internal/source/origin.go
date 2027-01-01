// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import "time"

// Origin names the library a source gives. A source keeps its key when it is edited to another server or
// account, and its revision tells the two apart. What gofi keeps from a source, such as its covers and the
// copies of its listings, is kept by its origin.
type Origin struct {
	// Key is the key of the source, such as local or subsonic:3.
	Key string
	// Revision is the source's revision, as [Connection] gives it.
	Revision int64
}

// Origin returns the origin of the source with key, for what gofi keeps from the source.
//
// Parameters:
//   - key: the source's key, such as subsonic:3.
//
// Returns:
//   - Origin: the origin, at revision 0 for a source that is not listed but has a player, such as the stations.
//   - bool: whether the source is in the registry. The revision of one that is not, such as a removed
//     server, is not known.
func (r *Registry) Origin(key string) (Origin, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	conn, listed := r.listed[key]
	_, plays := r.players[key]

	return Origin{Key: key, Revision: conn.Revision}, listed || plays
}

// Reporter returns what tells the server of the listed source with key of its plays, with when the source began
// to give that server's library.
//
// Parameters:
//   - key: the source's key, such as subsonic:3.
//
// Returns:
//   - Reporter: the reporter, or nil for a source that is not connected, is not listed, or takes no reports.
//   - [time.Time]: the source's Since. A play from before then is not the server's.
func (r *Registry) Reporter(key string) (Reporter, time.Time) { //nolint:ireturn // A source holds it as an interface.
	r.mu.RLock()
	defer r.mu.RUnlock()

	conn := r.listed[key]

	return conn.Report, conn.Since
}

// Since returns when the source with key began to give the library it gives now.
//
// Parameters:
//   - key: the source's key, such as subsonic:3.
//
// Returns:
//   - [time.Time]: the source's Since, or the zero time for a source the registry does not list.
func (r *Registry) Since(key string) time.Time {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return r.listed[key].Since
}
