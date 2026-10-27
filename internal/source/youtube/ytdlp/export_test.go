// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

// LookFunc lets the integration tests give [ProbeWith] a PATH of their own.
type LookFunc = lookFunc

// ProbeWith lets the integration tests probe with their own PATH and the fake yt-dlp.
var ProbeWith = probeWith

// OutputLimit lets the integration tests print more than a run may.
const OutputLimit = outputLimit

// ErrNoVersion lets the integration tests match a runtime whose --version prints no version.
var ErrNoVersion = errNoVersion
