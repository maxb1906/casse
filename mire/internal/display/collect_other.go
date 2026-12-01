//go:build !windows

package display

import (
	"time"

	"github.com/maxb1906/casse/pkg/winapi"
)

// Collect hors Windows : état vide avec erreur explicite.
func Collect() *State {
	return &State{CollectedAt: time.Now().UTC(), Errors: map[string]string{"display": winapi.ErrNotWindows.Error()}}
}
