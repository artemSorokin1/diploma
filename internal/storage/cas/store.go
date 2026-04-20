package cas

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"diploma/internal/domain"
)

type Store struct {
	baseDir string
}

func New(baseDir string) *Store {
	return &Store{baseDir: baseDir}
}

func (s *Store) Put(_ context.Context, hash string, data []byte) error {
	path := s.pathForHash(hash)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("mkdir cas dir: %w", err)
	}

	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat cas file: %w", err)
	}

	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write cas block: %w", err)
	}
	return nil
}

func (s *Store) Get(_ context.Context, hash string) ([]byte, error) {
	path := s.pathForHash(hash)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read cas block: %w", err)
	}
	return data, nil
}

func (s *Store) Has(_ context.Context, hash string) (bool, error) {
	path := s.pathForHash(hash)
	_, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("stat cas block: %w", err)
	}
	return true, nil
}

func (s *Store) RelativePath(hash string) string {
	if len(hash) < 2 {
		return hash
	}
	return filepath.Join(hash[:2], strings.ToLower(hash))
}

func (s *Store) pathForHash(hash string) string {
	return filepath.Join(s.baseDir, s.RelativePath(hash))
}
