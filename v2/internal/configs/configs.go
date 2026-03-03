package configs

import (
	"encoding/json"
	"fmt"
	"os"
	"shirazMetro/internal/models"
	// "shirazMetro/internal/utils"

	"github.com/joho/godotenv"
)

var MetroSchedules models.MetroSchedules
var MetroStationsList models.MetroStationsList

func LoadSchedule() error {
	const configPath = "internal/configs/metroSchedule.json"

	data, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", configPath, err)
	}

	if err := json.Unmarshal(data, &MetroSchedules); err != nil {
		return fmt.Errorf("invalid JSON in %s: %w", configPath, err)
	}

	return nil
}


func LoadLineOneStations() error {
	const configPath = "internal/configs/lineOneStations.json"

	data, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", configPath, err)
	}

	if err := json.Unmarshal(data, &MetroSchedules); err != nil {
		return fmt.Errorf("invalid JSON in %s: %w", configPath, err)
	}

	return nil
}


type EnvConfig struct {
	APIBaseURL string
	RedisURL   string
	Port       string
}

var Env EnvConfig

func LoadEnv() error {
	// Load .env only if present (safe for production)
	_ = godotenv.Load()

	Env = EnvConfig{
		APIBaseURL: getEnv("OSM_URL", ""),
		RedisURL:   getEnv("REDIS_URL", ""),
		Port:       getEnv("PORT", "8080"),
	}

	if Env.APIBaseURL == "" {
		return fmt.Errorf("API_BASE_URL is required")
	}

	return nil
}

func getEnv(key, defaultVal string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return defaultVal
}