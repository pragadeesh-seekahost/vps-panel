// Package fault holds the errors every service shares, so the API maps them in one place.
package fault

import "errors"

type Invalid string

func (e Invalid) Error() string { return string(e) }

var ErrNotFound = errors.New("not found")
