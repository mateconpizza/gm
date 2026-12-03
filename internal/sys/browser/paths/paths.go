// Package browserpath provides functions to generate platform-specific paths
// for browser profiles and bookmark files.
package browserpath

import "path/filepath"

type BrowserFiles struct {
	profiles  string
	bookmarks string
}

var (
	gecko = BrowserFiles{
		profiles:  "profiles.ini",
		bookmarks: "places.sqlite",
	}

	blink = BrowserFiles{
		profiles:  "Local State",
		bookmarks: "Bookmarks",
	}
)

// GeckoBookmarkPath returns the path to the Gecko-based browser's bookmarks file.
func GeckoBookmarkPath(p string) (string, error) { return genGeckoBookmarksPath(p) }

// GeckoProfilePath returns the path to the Gecko-based browser's profile file.
func GeckoProfilePath(p string) (string, error) { return genGeckoProfilePath(p) }

// BlinkProfilePath returns the path to the Blink-based browser's profile file.
func BlinkProfilePath(p string) (string, error) { return genBlinkProfilePath(p) }

// BlinkBookmarksPath returns the path to the Blink-based browser's bookmarks file.
func BlinkBookmarksPath(p string) (string, error) { return genBlinkBookmarksPath(p) }

// FlatpakHome Gecko Flatpaks keep their dotdir inside the app's home.
func FlatpakHome(id, dir string) string { return filepath.Join(".var", "app", id, dir) }

// FlatpakConfig Blink Flatpaks use XDG_CONFIG_HOME=~/.var/app/<id>/config.
func FlatpakConfig(id, dir string) string { return filepath.Join(".var", "app", id, "config", dir) }

// SnapCommon returns the path inside a Snap application's common directory.
func SnapCommon(name, dir string) string { return filepath.Join("snap", name, "common", dir) }
