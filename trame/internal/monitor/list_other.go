//go:build !windows

package monitor

import (
	"time"

	"github.com/maxb1906/socle/v2/eventlog"
	"github.com/maxb1906/socle/v2/winapi"
)

// USBDevices hors Windows.
func USBDevices() ([]Dev, error) { return nil, winapi.ErrNotWindows }

// History hors Windows.
func History(time.Duration) ([]eventlog.Event, error) { return nil, winapi.ErrNotWindows }
