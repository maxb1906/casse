//go:build !windows

package comdb

import "github.com/maxb1906/casse/pkg/winapi"

// Collect hors Windows.
func Collect() *State { return &State{Error: winapi.ErrNotWindows.Error()} }

type noOps struct{}

// NewOps hors Windows.
func NewOps() Ops { return noOps{} }

func (noOps) RemoveDevice(string) error       { return winapi.ErrNotWindows }
func (noOps) WriteComDB([]byte) error         { return winapi.ErrNotWindows }
func (noOps) CreateRestorePoint(string) error { return winapi.ErrNotWindows }
