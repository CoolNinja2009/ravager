//go:build !windows

package env

// VolumeSerial is only for the shortcuts of Windows.
func VolumeSerial(string) (uint32, bool) { return 0, false }
