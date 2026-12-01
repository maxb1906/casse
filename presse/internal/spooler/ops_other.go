//go:build !windows

package spooler

import (
	"context"

	"github.com/maxb1906/casse/pkg/winapi"
)

type noOps struct{}

// NewOps hors Windows : toutes les opérations échouent.
func NewOps() Ops { return noOps{} }

func (noOps) StopSpooler(context.Context) error            { return winapi.ErrNotWindows }
func (noOps) StartSpooler(context.Context) error           { return winapi.ErrNotWindows }
func (noOps) SpoolerRunning() bool                         { return false }
func (noOps) SpoolDir() string                             { return "" }
func (noOps) CancelJob(string, uint32) error               { return winapi.ErrNotWindows }
func (noOps) DeleteQueue(string) error                     { return winapi.ErrNotWindows }
func (noOps) ExportQueue(string, string) ([]string, error) { return nil, winapi.ErrNotWindows }
func (noOps) DeletePort(string) error                      { return winapi.ErrNotWindows }
func (noOps) KillIsolationHosts() (int, error)             { return 0, winapi.ErrNotWindows }
func (noOps) EnableOperationalLog() error                  { return winapi.ErrNotWindows }
