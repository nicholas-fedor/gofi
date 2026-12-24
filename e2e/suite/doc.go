// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package suite holds what the packages of end-to-end tests share.
//
// Each package's TestMain calls [Main], which finds or builds the gofi binary into [Binary]. The
// Start functions start gofi for a test in a common state, such as with the default library at the
// 120x36 board's size. [OpenAlbum] and [PlayAlbum] take the running gofi on from there. The others read
// the screen and the log as more than one package's tests do.
//
// Every file but this one is behind the e2e build tag.
package suite
