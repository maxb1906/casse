//go:build !windows

package mire

import "github.com/maxb1906/socle/v2/winapi"

func moveSelfTo(int, int, int, int) error { return winapi.ErrNotWindows }
