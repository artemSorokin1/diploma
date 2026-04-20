package domain

import "errors"

var (
	ErrNotFound          = errors.New("not found")
	ErrConflictDetected  = errors.New("conflict detected")
	ErrIntegrityFailed   = errors.New("integrity check failed")
	ErrVersionNotApplied = errors.New("version not applied")
)
