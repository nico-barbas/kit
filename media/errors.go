package media

import "errors"

// Shared errors across the entire package

var (
	ErrNotFound = errors.New("media or object not found")
)
