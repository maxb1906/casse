//go:build !windows

package spooler

import "time"

// Collect hors Windows : instantané vide signalant l'indisponibilité.
func Collect(server string) *Snapshot {
	return &Snapshot{Target: server, CollectedAt: time.Now().UTC(), Policies: map[string]uint32{},
		CollectErrors: map[string]string{"all": "spouleur Windows indisponible sur ce système"}}
}

// SpoolDirectory hors Windows.
func SpoolDirectory() string { return "" }
