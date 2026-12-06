package file

import (
	"context"
	"os"
	"raft-toy/internal/config"
	"raft-toy/internal/store"
)

type FileStore struct {
	filepath string
	logFile  *os.File
}

func New(c config.FileStoreConfig) (*FileStore, error) {
	filepath := c.Filepath

	f, err := os.OpenFile(filepath, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0644)
	if err != nil {
		return nil, err
	}

	return &FileStore{
		logFile:  f,
		filepath: c.Filepath,
	}, nil
}

func (s *FileStore) Write(ctx context.Context, data store.WritableData) error {
	_, err := s.logFile.Write(data.Encode())
	if err != nil {
		return err
	}
	return nil
}

func (s *FileStore) ReadByIndex(ctx context.Context, index int) (store.WritableData, error) {
	return nil, nil
}

func (s *FileStore) ReadAll(ctx context.Context) ([]store.WritableData, error) {
	return nil, nil
}
