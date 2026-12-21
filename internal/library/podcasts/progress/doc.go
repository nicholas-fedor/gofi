// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package progress follows the playback controller and records how far each podcast episode plays,
// so it resumes there. It marks an episode finished once it is heard to near its end. It only
// writes the episodes' progress, and the podcasts library reads it back.
package progress
