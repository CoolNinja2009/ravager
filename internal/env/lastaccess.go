package env

// LastAccessFromValue reads a value of NtfsDisableLastAccessUpdate. The values 0 to 3 and 0x80000000 to
// 0x80000003 are known. The low bit 0 means "recorded". Another value gives false.
func LastAccessFromValue(v uint64) bool {
	base := v &^ 0x80000000
	if base > 3 {
		return false
	}
	return base&1 == 0
}
