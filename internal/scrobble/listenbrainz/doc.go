// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package listenbrainz submits listens to ListenBrainz through the submit-listens API: what
// plays now and the plays that count. Each call carries the user's token in the Authorization
// header only, so no URL or error ever holds it.
//
// [Service] is ListenBrainz as one of gofi's scrobbling services. It signs in with the user
// token and opens the sender that reports to ListenBrainz.
package listenbrainz
