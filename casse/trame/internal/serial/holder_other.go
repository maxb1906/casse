//go:build !windows

package serial

import "errors"

// Holders hors Windows.
func Holders(string) ([]Holder, error) { return nil, errors.New("disponible uniquement sous Windows") }

// InUse hors Windows.
func InUse(string) bool { return false }
