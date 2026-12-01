//go:build !windows

package scanto

// CollectLocalSMB hors Windows : configuration inconnue.
func CollectLocalSMB() LocalSMB { return LocalSMB{} }
