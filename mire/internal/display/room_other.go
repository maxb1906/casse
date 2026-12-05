//go:build !windows

package display

// CollectRoom : non pris en charge hors Windows.
func CollectRoom() Room { return Room{} }
