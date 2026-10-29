// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package lastfmtest serves a fake Last.fm API for tests. It knows one API account and one user.
// It checks every call's signature against the shared secret. It signs the user in through the
// desktop authorization flow and records what plays now and the scrobbles.
package lastfmtest
