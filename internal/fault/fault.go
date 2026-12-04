// Package fault holds the errors every service shares, so the API maps them
// to responses in one place.
package fault

import "errors"

// Invalid is a request the user must correct; its text is written for them.
type Invalid string

func (e Invalid) Error() string { return string(e) }

var ErrNotFound = errors.New("not found")
