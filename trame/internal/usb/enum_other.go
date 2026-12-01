//go:build !windows

package usb

import "time"

// Enumerate hors Windows : arbre vide signalant l'indisponibilité.
func Enumerate() *Tree {
	return &Tree{CollectedAt: time.Now().UTC(), Errors: map[string]string{"usb": "énumération USB disponible uniquement sous Windows"}}
}
