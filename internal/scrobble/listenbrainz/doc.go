// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package listenbrainz submits listens to ListenBrainz: what plays now, and the plays that
// count, through the submit-listens API. Each call carries the user's token in the
// Authorization header only, so no URL or error ever holds it.
package listenbrainz
