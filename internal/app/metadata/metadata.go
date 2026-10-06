// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package metadata

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"sync"
	"time"
)

const (
	// Name is the application name.
	Name = "gofi"
	// DefaultVersion is used when no version information is available.
	DefaultVersion = "dev"
	// EmptyString is a sentinel for empty string checks.
	emptyString = ""
)

var (
	// Version is the full semantic version string.
	Version = DefaultVersion
	// CommitSHA is the git commit hash at build time.
	CommitSHA = ""
	// BuildTime is the timestamp of the build.
	BuildTime = ""

	// VersionOnce ensures version is initialized only once.
	versionOnce sync.Once
)

// VersionInfo holds complete version data for display/export.
type VersionInfo struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	CommitSHA string `json:"commitSha,omitempty"`
	BuildTime string `json:"buildTime,omitempty"`
	GoVersion string `json:"goVersion,omitempty"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
}

// initVersion populates Version from Go build info when no version was injected
// via -ldflags, so `go install` builds still report their module version.
func initVersion() {
	if Version != DefaultVersion {
		return
	}

	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "(devel)" {
		Version = info.Main.Version
	}
}

// String returns a human-readable version string.
func String() string {
	versionOnce.Do(initVersion)

	if CommitSHA != emptyString {
		return fmt.Sprintf("%s (%s)", Version, CommitSHA)
	}

	return Version
}

// GetGoVersion returns the Go toolchain version, or "unknown" if unavailable.
func GetGoVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.GoVersion != emptyString {
		return info.GoVersion
	}

	return "unknown"
}

// ConvertToLocal converts an RFC3339 UTC timestamp to a local time string.
func ConvertToLocal(utcStr string) string {
	if utcStr == emptyString {
		return emptyString
	}

	utcTime, err := time.Parse(time.RFC3339, utcStr)
	if err != nil {
		return utcStr
	}

	localTime := utcTime.In(time.Local)

	return localTime.Format("2006-01-02 15:04:05 MST")
}

// GetInfo returns populated VersionInfo with raw version (no commit suffix).
func GetInfo() VersionInfo {
	versionOnce.Do(initVersion)

	commitSHA := ""
	if CommitSHA != emptyString {
		commitSHA = CommitSHA
	}

	buildTime := ""
	if BuildTime != emptyString {
		buildTime = ConvertToLocal(BuildTime)
	}

	info := VersionInfo{
		Name:      Name,
		Version:   Version,
		CommitSHA: commitSHA,
		BuildTime: buildTime,
		GoVersion: GetGoVersion(),
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
	}

	return info
}
