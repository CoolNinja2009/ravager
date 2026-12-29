//go:build windows

package env

import "golang.org/x/sys/windows"

// VolumeSerial gives the serial number of the volume at the root of a drive (for example C:\). false: not known.
func VolumeSerial(root string) (uint32, bool) {
	p, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return 0, false
	}
	var serial uint32
	err = windows.GetVolumeInformation(p, nil, 0, &serial, nil, nil, nil, 0)
	return serial, err == nil && serial != 0
}
