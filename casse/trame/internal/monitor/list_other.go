//go:build !windows

package monitor

import (
	"time"

	"suites/shared/eventlog"
	"suites/shared/winapi"
)

// USBDevices hors Windows.
func USBDevices() ([]Dev, error) { return nil, winapi.ErrNotWindows }

// History hors Windows.
func History(time.Duration) ([]eventlog.Event, error) { return nil, winapi.ErrNotWindows }
