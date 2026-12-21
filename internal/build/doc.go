// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package build describes the running gofi binary: its name, version, commit, and build time.
//
// The version comes from the linker when the release build sets it, and from the module's build
// information otherwise, which is where a go install build gets its module version. Every reader
// goes through [Version], [Read], or [UserAgent], which resolve it once.
//
// # Build-Time Injection
//
// The release and install builds set the three values with ldflags:
//
//	go build -ldflags "-X 'github.com/nicholas-fedor/gofi/internal/build.version=v1.0.0' \
//		-X 'github.com/nicholas-fedor/gofi/internal/build.commit=abc123' \
//		-X 'github.com/nicholas-fedor/gofi/internal/build.date=2025-01-15T12:00:00Z'"
package build
