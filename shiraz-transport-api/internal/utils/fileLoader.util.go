package utils

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
)

// FileLoader reads a JSON file from disk and unmarshals it into target.
// target must be a pointer.
func FileLoader(configPath string, target any) error {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", configPath, err)
	}
	return UnmarshalJSON(configPath, data, target)
}

// FSLoader reads a JSON file from an fs.FS — an embed.FS in production — and
// unmarshals it into target. Reading from the embedded filesystem means the
// binary carries its own data and no longer depends on the working directory.
func FSLoader(fsys fs.FS, configPath string, target any) error {
	data, err := fs.ReadFile(fsys, configPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", configPath, err)
	}
	return UnmarshalJSON(configPath, data, target)
}

// UnmarshalJSON decodes data into target, tagging the error with the source name.
func UnmarshalJSON(name string, data []byte, target any) error {
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("invalid JSON in %s: %w", name, err)
	}
	return nil
}
