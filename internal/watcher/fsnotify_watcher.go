package watcher

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/fsnotify/fsnotify"
)

type Event struct {
	RelativePath string
}

type FSNotifyWatcher struct {
	root   string
	logger *slog.Logger
}

func NewFSNotifyWatcher(root string, logger *slog.Logger) *FSNotifyWatcher {
	return &FSNotifyWatcher{
		root:   root,
		logger: logger,
	}
}

func (w *FSNotifyWatcher) Start(ctx context.Context) (<-chan Event, <-chan error, error) {
	if err := os.MkdirAll(w.root, 0o755); err != nil {
		return nil, nil, err
	}

	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, nil, err
	}

	if err := fw.Add(w.root); err != nil {
		_ = fw.Close()
		return nil, nil, err
	}
	_ = filepath.WalkDir(w.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || path == w.root {
			return nil
		}
		_ = fw.Add(path)
		return nil
	})

	out := make(chan Event, 64)
	errs := make(chan error, 8)

	go func() {
		defer close(out)
		defer close(errs)
		defer fw.Close()

		for {
			select {
			case <-ctx.Done():
				return
			case e, ok := <-fw.Events:
				if !ok {
					return
				}
				if !isInteresting(e) {
					continue
				}

				rel, err := filepath.Rel(w.root, e.Name)
				if err != nil {
					errs <- err
					continue
				}
				if rel == "." {
					continue
				}

				stat, err := os.Stat(e.Name)
				if err == nil && stat.IsDir() {
					_ = fw.Add(e.Name)
					continue
				}
				if err != nil && !errors.Is(err, os.ErrNotExist) {
					errs <- err
					continue
				}

				out <- Event{RelativePath: rel}
			case err, ok := <-fw.Errors:
				if !ok {
					return
				}
				errs <- err
			}
		}
	}()

	w.logger.Info("file watcher started", "root", w.root)
	return out, errs, nil
}

func isInteresting(e fsnotify.Event) bool {
	return e.Has(fsnotify.Write) || e.Has(fsnotify.Create) || e.Has(fsnotify.Rename)
}
