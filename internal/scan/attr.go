package scan

// Raw attribute bits of Windows (FILE_ATTRIBUTE_*). They have the same value on all systems.
const (
	AttrDir        = 0x10
	AttrOffline    = 0x1000
	AttrReparse    = 0x400
	AttrRecallOpen = 0x40000
	AttrRecallData = 0x400000
)
