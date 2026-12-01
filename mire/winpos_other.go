//go:build !windows

package mire

import "github.com/maxb1906/casse/pkg/winapi"

func moveSelfTo(int, int, int, int) error { return winapi.ErrNotWindows }
