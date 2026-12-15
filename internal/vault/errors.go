package vault

import "errors"

var ErrUserAlreadyExists = errors.New("user already exists")

// ErrInvalidName is returned for a file name that is not a UUID.
var ErrInvalidName = errors.New("invalid file name")

// ErrFileExists is returned when a file would be overwritten.
var ErrFileExists = errors.New("the file already exists")

// ErrUserNotFound es un error tipado y único en memoria
var ErrUserNotFound = errors.New("user doesn't exists")

// ErrInvalidSearch is returned when a search is empty or too long.
var ErrInvalidSearch = errors.New("invalid search")

// ErrSearchUnavailable is returned when the search model cannot be used.
var ErrSearchUnavailable = errors.New("search is not available")

// ErrModelNotFound is returned when no model has the requested type and id.
var ErrModelNotFound = errors.New("model not found")
