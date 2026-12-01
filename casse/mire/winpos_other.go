//go:build !windows

package mire

import "suites/shared/winapi"

func moveSelfTo(int, int, int, int) error { return winapi.ErrNotWindows }
