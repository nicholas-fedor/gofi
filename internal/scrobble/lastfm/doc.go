// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package lastfm scrobbles to Last.fm with the user's own API account: it signs gofi in through
// the desktop authorization flow, then reports what plays now and the plays that count.
//
// Every call is a signed form post, whose api_sig is the MD5 of the parameters sorted by name,
// each name followed by its value, then the shared secret. The API key, the shared secret and
// the session key travel only in the post body, so no URL or error ever holds them.
package lastfm
