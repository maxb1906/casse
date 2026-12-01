//go:build !windows

package scanner

// CurrentKLID hors Windows : inconnu.
func CurrentKLID() string { return "" }
