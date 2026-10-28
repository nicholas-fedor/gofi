// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package directorytest serves a fake radio-browser.info server for tests, so no test reaches the
// real directory: it lists a few stations, searches them, ranks them, lists their tags,
// countries and languages, and counts the clicks it is sent.
package directorytest
