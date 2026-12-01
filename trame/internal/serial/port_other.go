//go:build !windows && !linux

package serial

import "errors"

// List non pris en charge.
func List() ([]string, error) { return nil, nil }

// Open non pris en charge.
func Open(Config) (Port, error) {
	return nil, errors.New("port série non pris en charge sur ce système")
}
