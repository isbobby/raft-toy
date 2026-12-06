package config

import "os"

type Config struct {
	FileStoreConfig
}

func Load() *Config {
	cfg := Config{
		FileStoreConfig: FileStoreConfig{
			Filepath: os.Getenv("RAFT_LOG_FILEPATH")},
	}

	return &cfg
}
