package configs

import (
	"encoding/json"
	"fmt"
	"os"
	"shirazMetro/internal/models"
)

var Metro models.MetroConfig

func LoadSchedule() error {
	const configPath = "internal/configs/metro_schedule.json"

	data, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", configPath, err)
	}

	if err := json.Unmarshal(data, &Metro); err != nil {
		return fmt.Errorf("invalid JSON in %s: %w", configPath, err)
	}

	return nil
}