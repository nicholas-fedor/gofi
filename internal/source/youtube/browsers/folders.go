// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browsers

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/adrg/xdg"
)

// Places are the folders this computer keeps browser profiles under. They are the browsers'
// own folders rather than gofi's, so they follow what each browser uses on each system: the XDG
// config home on Linux alone, Application Support on macOS, and %APPDATA% and %LOCALAPPDATA% on
// Windows.
type Places struct {
	// goos is the system, as [runtime.GOOS] names it.
	goos string
	// home is the user's home folder.
	home string
	// config is the XDG config home on Linux, such as ~/.config.
	config string
	// appData is %APPDATA% on Windows, the roaming application data.
	appData string
	// localAppData is %LOCALAPPDATA% on Windows.
	localAppData string
}

// root is a folder a browser keeps its profiles in.
type root struct {
	// dir is the folder: the one holding profiles.ini for Firefox and its forks, or the user
	// data folder for a Chromium browser.
	dir string
	// byName reports whether yt-dlp finds the browser's profiles in dir by the browser's name
	// alone, so gofi passes it the name rather than a path.
	byName bool
}

// firefoxFolders are where a browser of the Firefox family keeps its profiles.ini on each
// system.
type firefoxFolders struct {
	// mac is the folder under ~/Library/Application Support on macOS.
	mac string
	// windows is the folder under %APPDATA% on Windows.
	windows string
	// windowsLocal is a folder under %LOCALAPPDATA% on Windows, or "".
	windowsLocal string
	// linux are the folders on Linux, in the order gofi looks. A folder lies under the home
	// folder, such as .zen, or under the XDG config home when it starts with $XDG_CONFIG_HOME/.
	linux []string
}

// chromiumFolders are where a Chromium browser keeps its user data on each system.
type chromiumFolders struct {
	// linux is the folder under the XDG config home on Linux, which yt-dlp finds by name.
	linux string
	// mac is the folder under ~/Library/Application Support on macOS.
	mac string
	// windows is the folder under %LOCALAPPDATA% on Windows, or under %APPDATA% when roaming.
	windows string
	// sandboxed are the flatpak and snap folders under the home folder on Linux, which yt-dlp
	// does not look in.
	sandboxed []string
	// roaming reports whether the Windows folder is under %APPDATA%.
	roaming bool
}

// The systems whose folders differ, and the prefix the folder lists use for the XDG config home.
const (
	// systemMac is macOS.
	systemMac = "darwin"
	// systemWindows is Windows.
	systemWindows = "windows"
	// configBase starts a Linux folder that lies under the XDG config home rather than the home
	// folder.
	configBase = "$XDG_CONFIG_HOME/"
)

var (
	// firefoxFamily lists where Firefox and its forks keep their profiles.ini. Firefox follows
	// yt-dlp's own list (yt_dlp/cookies.py, "_firefox_browser_dirs"), with the parent of its
	// Profiles folder on macOS and Windows, where profiles.ini lives. A fork keeps its legacy
	// folder, such as ~/.zen, whenever it exists, and gofi looks there first. New installs of
	// Zen, LibreWolf and Floorp use the XDG config home instead. A flatpak keeps both under
	// ~/.var/app/<app ID>, whose config folder is the app's XDG config home. The folders come
	// from the forks' sources:
	//   - Zen: src/toolkit/xre/nsXREDirProvider-cpp.patch in https://github.com/zen-browser/desktop
	//   - LibreWolf: https://librewolf.net/docs/faq/ and
	//     https://codeberg.org/librewolf/source/src/branch/main/patches/xdg-dir.patch
	//   - Floorp: .github/workflows/scripts/verify_linux_profile_paths.py in
	//     https://github.com/Floorp-Projects/Floorp-Runtime
	//   - Waterfox, which keeps "~/.waterfox" alone:
	//     "waterfox/moz.configure" in https://github.com/BrowserWorks/waterfox
	//   - The flatpaks: https://github.com/flathub/app.zen_browser.zen,
	//     https://github.com/flathub/io.gitlab.librewolf-community,
	//     https://github.com/flathub/one.ablaze.floorp and https://github.com/flathub/net.waterfox.waterfox
	firefoxFamily = map[string]firefoxFolders{
		browserFirefox: {
			linux: []string{
				configBase + "mozilla/firefox", ".mozilla/firefox",
				".var/app/org.mozilla.firefox/config/mozilla/firefox",
				".var/app/org.mozilla.firefox/.mozilla/firefox", "snap/firefox/common/.mozilla/firefox",
			},
			mac: "Firefox", windows: `Mozilla\Firefox`,
			windowsLocal: `Packages\Mozilla.Firefox_n80bbvh6b1yt2\LocalCache\Roaming\Mozilla\Firefox`,
		},
		browserZen: {
			linux: []string{
				".zen", configBase + "zen", ".var/app/app.zen_browser.zen/.zen",
				".var/app/app.zen_browser.zen/config/zen",
			},
			mac: "zen", windows: "zen", windowsLocal: "",
		},
		browserLibreWolf: {
			linux: []string{
				".librewolf", configBase + "librewolf/librewolf", ".var/app/io.gitlab.librewolf-community/.librewolf",
				".var/app/io.gitlab.librewolf-community/config/librewolf/librewolf",
			},
			mac: "librewolf", windows: "librewolf", windowsLocal: "",
		},
		browserFloorp: {
			linux: []string{
				".floorp", configBase + "floorp", ".var/app/one.ablaze.floorp/.floorp",
				".var/app/one.ablaze.floorp/config/floorp",
			},
			mac: "Floorp", windows: "Floorp", windowsLocal: "",
		},
		browserWaterfox: {
			linux: []string{".waterfox", ".var/app/net.waterfox.waterfox/.waterfox"},
			mac:   "Waterfox", windows: "Waterfox", windowsLocal: "",
		},
	}
	// chromiumFamily lists where the Chromium browsers keep their user data, as yt-dlp finds it
	// (yt_dlp/cookies.py, "_get_chromium_based_browser_settings"), with the flatpak and snap
	// folders it misses. A flatpak keeps an app's XDG config home at ~/.var/app/<app ID>/config
	// (https://docs.flatpak.org/en/latest/conventions.html#xdg-base-directories):
	//   - Brave: the flatpak "com.brave.Browser", and the snap brave, whose XDG config home is
	//     ~/snap/brave/current/.config
	//     (chromium_src/chrome/common/chrome_paths_linux.cc in https://github.com/brave/brave-core).
	//   - Chrome: the flatpak "com.google.Chrome"
	//     (https://github.com/flathub/com.google.Chrome/blob/master/chrome.sh). Google publishes
	//     no snap.
	//   - Chromium: the flatpak "org.chromium.Chromium"
	//     (https://github.com/flathub/org.chromium.Chromium/blob/master/chromium.sh), and the
	//     snap chromium, which keeps its profile in ~/snap/chromium/common/chromium
	//     (https://git.launchpad.net/~chromium-team/chromium-browser/+git/snap-from-source/tree/snapcraft.yaml).
	chromiumFamily = map[string]chromiumFolders{
		browserBrave: {
			linux: "BraveSoftware/Brave-Browser",
			sandboxed: []string{
				".var/app/com.brave.Browser/config/BraveSoftware/Brave-Browser",
				"snap/brave/current/.config/BraveSoftware/Brave-Browser",
			},
			mac: "BraveSoftware/Brave-Browser", windows: `BraveSoftware\Brave-Browser\User Data`, roaming: false,
		},
		browserChrome: {
			linux: "google-chrome", sandboxed: []string{".var/app/com.google.Chrome/config/google-chrome"},
			mac: "Google/Chrome", windows: `Google\Chrome\User Data`, roaming: false,
		},
		browserChromium: {
			linux: "chromium",
			sandboxed: []string{
				".var/app/org.chromium.Chromium/config/chromium", "snap/chromium/common/chromium",
			},
			mac: "Chromium", windows: `Chromium\User Data`, roaming: false,
		},
		browserEdge: {
			linux: "microsoft-edge", sandboxed: nil, mac: "Microsoft Edge", windows: `Microsoft\Edge\User Data`,
			roaming: false,
		},
		browserOpera: {
			linux: "opera", sandboxed: nil, mac: "com.operasoftware.Opera", windows: `Opera Software\Opera Stable`,
			roaming: true,
		},
		browserVivaldi: {
			linux: "vivaldi", sandboxed: nil, mac: "Vivaldi", windows: `Vivaldi\User Data`, roaming: false,
		},
		browserWhale: {
			linux: "naver-whale", sandboxed: nil, mac: "Naver/Whale", windows: `Naver\Naver Whale\User Data`,
			roaming: false,
		},
	}
)

// System returns the folders of this computer.
//
// Returns:
//   - Places: the folders.
func System() Places {
	return Places{
		goos: runtime.GOOS, home: xdg.Home, config: xdg.ConfigHome, appData: os.Getenv("APPDATA"),
		localAppData: os.Getenv("LOCALAPPDATA"),
	}
}

// appSupport returns ~/Library/Application Support on macOS.
//
// Returns:
//   - string: the folder, or "" without a home folder.
func (p *Places) appSupport() string {
	if p.home == "" {
		return ""
	}

	return filepath.Join(p.home, "Library", "Application Support")
}

// chromiumRoots returns the user data folders of a Chromium browser.
//
// Parameters:
//   - folders: the browser's folders.
//
// Returns:
//   - []root: the folders on this system, the one yt-dlp finds by name first.
func (p *Places) chromiumRoots(folders *chromiumFolders) []root {
	base, dir := p.config, folders.linux

	switch p.goos {
	case systemMac:
		base, dir = p.appSupport(), folders.mac
	case systemWindows:
		base, dir = p.localAppData, folders.windows
		if folders.roaming {
			base = p.appData
		}
	default:
		// Linux and the other systems yt-dlp treats as Linux.
	}

	var found []root

	if base != "" {
		found = append(found, root{dir: joinFolder(base, dir), byName: true})
	}

	if p.goos == systemMac || p.goos == systemWindows || p.home == "" {
		return found
	}

	for _, sandboxed := range folders.sandboxed {
		found = append(found, root{dir: joinFolder(p.home, sandboxed), byName: false})
	}

	return found
}

// firefoxRoots returns the folders a browser of the Firefox family keeps its profiles.ini in.
//
// Parameters:
//   - folders: the browser's folders.
//
// Returns:
//   - []root: the folders on this system.
func (p *Places) firefoxRoots(folders *firefoxFolders) []root {
	var found []root

	add := func(base, dir string) {
		if base != "" && dir != "" {
			found = append(found, root{dir: joinFolder(base, dir), byName: false})
		}
	}

	switch p.goos {
	case systemMac:
		add(p.appSupport(), folders.mac)
	case systemWindows:
		add(p.appData, folders.windows)
		add(p.localAppData, folders.windowsLocal)
	default:
		for _, dir := range folders.linux {
			if inConfig, ok := strings.CutPrefix(dir, configBase); ok {
				add(p.config, inConfig)
			} else {
				add(p.home, dir)
			}
		}
	}

	return found
}

// roots returns the folders a browser keeps its profiles in on this system, in the order gofi
// looks. A folder under a base this computer does not name is left out.
//
// Parameters:
//   - browser: the browser.
//
// Returns:
//   - []root: the folders, which may not exist.
func (p *Places) roots(browser string) []root {
	if folders, ok := firefoxFamily[browser]; ok {
		return p.firefoxRoots(&folders)
	}

	if folders, ok := chromiumFamily[browser]; ok {
		return p.chromiumRoots(&folders)
	}

	return nil
}

// joinFolder joins a folder from the lists, written with slashes or backslashes, to its base.
//
// Parameters:
//   - base: the base folder.
//   - dir: the folder under it, such as .zen or Mozilla\Firefox.
//
// Returns:
//   - string: the joined folder.
func joinFolder(base, dir string) string {
	return filepath.Join(base, filepath.FromSlash(strings.ReplaceAll(dir, `\`, "/")))
}
