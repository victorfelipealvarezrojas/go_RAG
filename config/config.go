package config

import (
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	BaseUrl          string
	ApiKey           string
	Model            string
	SystemPromptFile string
}

func Load() Config {

	_ = godotenv.Load()

	cfg := Config{
		BaseUrl:          os.Getenv("OPENAI_BASE_URL"),
		ApiKey:           os.Getenv("OPENAI_API_KEY"),
		Model:            os.Getenv("OPENAI_MODEL"),
		SystemPromptFile: os.Getenv("SYSTEM_PROMPT_FILE"),
	}

	if cfg.BaseUrl == "" {
		cfg.BaseUrl = "https://api.openai.com/v1"
	}

	if cfg.Model == "" {
		cfg.Model = "gpt-4o-mini"
	}

	return cfg
}
