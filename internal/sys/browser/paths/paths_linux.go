package browserpath

import (
	"fmt"
	"os"
	"path/filepath"
)

// genGeckoProfilePath generates the file path to the Gecko-based browser's
// profile configuration on Linux.
func genGeckoProfilePath(p string) (string, error) {
	root, err := resolveLinuxHomePath(p)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, gecko.profiles), nil
}

// genGeckoBookmarksPath generates the file path to the Gecko-based browser's
// bookmarks database on Linux.
func genGeckoBookmarksPath(p string) (string, error) {
	root, err := resolveLinuxHomePath(p)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "%s", gecko.bookmarks), nil
}

// genBlinkProfilePath generates the file path to the Blink-based browser's
// profile configuration on Linux.
func genBlinkProfilePath(p string) (string, error) {
	root, err := resolveLinuxHomePath(p)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, blink.profiles), nil
}

// genBlinkBookmarksPath generates the file path to the Blink-based browser's
// bookmarks file on Linux.
func genBlinkBookmarksPath(p string) (string, error) {
	root, err := resolveLinuxHomePath(p)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "%s", blink.bookmarks), nil
}

func resolveLinuxHomePath(p string) (string, error) {
	if filepath.IsAbs(p) {
		return filepath.Clean(p), nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("get home directory: %w", err)
	}

	return filepath.Join(home, p), nil
}
