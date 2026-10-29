// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package build

import (
	"runtime"
	"runtime/debug"
	"sync"
	"time"
)

// Info is the description of the binary that gofi version prints.
type Info struct {
	// Name is the application name.
	Name string `json:"name"`
	// Version is the release version, or dev for an untagged build.
	Version string `json:"version"`
	// CommitSHA is the short commit the binary was built from, or "" when unknown.
	CommitSHA string `json:"commitSha,omitempty"`
	// BuildTime is when the binary was built, in local time, or "" when unknown.
	BuildTime string `json:"buildTime,omitempty"`
	// GoVersion is the Go toolchain that built the binary.
	GoVersion string `json:"goVersion,omitempty"`
	// OS is the operating system the binary runs on.
	OS string `json:"os"`
	// Arch is the architecture the binary runs on.
	Arch string `json:"arch"`
}

// Name is the application name, which also names gofi to the sound server and to web services.
const Name = "gofi"

// DefaultVersion is the version of a build the linker did not stamp and the module does not name.
const DefaultVersion = "dev"

// The linker sets these three in release and install builds. Readers use the accessors, which
// resolve the version from the module's build information when the linker left it unset.
var (
	// version is the release version.
	version = DefaultVersion
	// commit is the short commit SHA.
	commit = ""
	// date is the build time in RFC 3339 UTC.
	date = ""

	// resolved guards the one-time resolution of version.
	resolved sync.Once
)

// Version returns the release version the linker set. A build the linker did not stamp reports the
// module version of a go install build, or [DefaultVersion] when the module names none.
//
// Returns:
//   - string: the version, never "".
func Version() string {
	resolved.Do(resolve)

	return version
}

// Read returns the description of the binary.
//
// Returns:
//   - Info: the name, version, commit, build time, toolchain and platform.
func Read() Info {
	return Info{
		Name:      Name,
		Version:   Version(),
		CommitSHA: commit,
		BuildTime: localTime(date),
		GoVersion: goVersion(),
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
	}
}

// UserAgent returns the User-Agent that names gofi and its version to a web service.
//
// Returns:
//   - string: the User-Agent, such as gofi/0.1.0.
func UserAgent() string {
	return Name + "/" + Version()
}

// String returns the one-line description: the name, the version and the commit when known.
//
// Returns:
//   - string: such as gofi v1.2.3 (abc123).
func (i Info) String() string {
	if i.CommitSHA != "" {
		return i.Name + " " + i.Version + " (" + i.CommitSHA + ")"
	}

	return i.Name + " " + i.Version
}

// resolve replaces the default version with the module version of a go install build.
func resolve() {
	if version != DefaultVersion {
		return
	}

	info, ok := debug.ReadBuildInfo()
	if ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		version = info.Main.Version
	}
}

// goVersion returns the Go toolchain that built the binary.
//
// Returns:
//   - string: such as go1.27.3, or unknown.
func goVersion() string {
	info, ok := debug.ReadBuildInfo()
	if ok && info.GoVersion != "" {
		return info.GoVersion
	}

	return "unknown"
}

// localTime shows an RFC 3339 build time in local time.
//
// Parameters:
//   - stamp: the build time, or "".
//
// Returns:
//   - string: the local time. It is stamp itself when stamp does not parse, and "" for "".
func localTime(stamp string) string {
	if stamp == "" {
		return ""
	}

	parsed, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return stamp
	}

	return parsed.In(time.Local).Format("2006-01-02 15:04:05 MST")
}
