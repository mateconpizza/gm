package browserpath

import (
	"os"
	"path/filepath"
)

// genGeckoProfilePath generates the file path to the Gecko-based browser's
// profile configuration.
func genGeckoProfilePath(p string) (string, error) {
	appData := os.Getenv("APPDATA")
	return filepath.Join(appData, p, gecko.profiles), nil
}

// genGeckoBookmarksPath generates the file path to the Gecko-based browser's
// bookmarks database.
func genGeckoBookmarksPath(p string) (string, error) {
	appData := os.Getenv("APPDATA")
	return filepath.Join(appData, p, "%s", gecko.bookmarks), nil
}

// genBlinkProfilePath generates the file path to the Blink-based browser's
// profile configuration.
func genBlinkProfilePath(p string) (string, error) {
	localAppData := os.Getenv("LOCALAPPDATA")
	return filepath.Join(localAppData, p, blink.profiles), nil
}

// genBlinkBookmarksPath generates the file path to the Blink-based browser's
// bookmarks file.
func genBlinkBookmarksPath(p string) (string, error) {
	localAppData := os.Getenv("LOCALAPPDATA")
	return filepath.Join(localAppData, p, "%s", blink.bookmarks), nil
}
