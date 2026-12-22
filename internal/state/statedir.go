package state

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// DefaultStateDir returns the directory used to store runtime session info.
// On macOS this is typically ~/Library/Application Support/canvas.
func DefaultStateDir() (string, error) {
	if override, ok := os.LookupEnv("CANVAS_STATE_DIR"); ok {
		if strings.TrimSpace(override) == "" {
			return "", errors.New("CANVAS_STATE_DIR must not be blank")
		}
		return override, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "canvas"), nil
}
