// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package cache keeps a live source's recent listings in memory. A [Browser] sits in front of
// a source's [sources.Browser] and answers repeated requests itself, so paging back over albums
// already seen, or switching back to a source, does not ask its server again. [Browser.Refresh]
// drops everything it holds, for a reload the user asks for.
package cache
