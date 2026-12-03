package browserpath

import (
	"fmt"
	"os"
	"path/filepath"
)

// genGeckoProfilePath generates the file path to the Gecko-based browser's
// profile configuration on macOS.
func genGeckoProfilePath(p string) (string, error) {
	h, err := resolveDarwinSupportPath(p)
	if err != nil {
		return "", err
	}
	return filepath.Join(h, p, gecko.profiles), nil
}

// genGeckoBookmarksPath generates the file path to the Gecko-based browser's
// bookmarks database on macOS.
func genGeckoBookmarksPath(p string) (string, error) {
	h, err := resolveDarwinSupportPath(p)
	if err != nil {
		return "", err
	}
	return filepath.Join(h, p, "%s", gecko.bookmarks), nil
}

// genBlinkBookmarksPath generates the file path to the Blink-based browser's
// bookmarks file on macOS.
func genBlinkBookmarksPath(p string) (string, error) {
	h, err := resolveDarwinSupportPath(p)
	if err != nil {
		return "", err
	}
	return filepath.Join(h, p, "%s", blink.bookmarks), nil
}

// genBlinkProfilePath generates the file path to the Blink-based browser's
// profile configuration on macOS.
func genBlinkProfilePath(p string) (string, error) {
	h, err := resolveDarwinSupportPath(p)
	if err != nil {
		return "", err
	}
	return filepath.Join(h, p, blink.profiles), nil
}

func resolveDarwinSupportPath(p string) (string, error) {
	if filepath.IsAbs(p) {
		return filepath.Clean(p), nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("get home directory: %w", err)
	}

	return filepath.Join(home, "Library", "Application Support", p), nil
}
