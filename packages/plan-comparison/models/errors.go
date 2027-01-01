package models

import "errors"

// ErrNoSnapshot is returned when a snapshot restore is requested but no snapshot row exists.
var ErrNoSnapshot = errors.New("store: no plan snapshot available")
