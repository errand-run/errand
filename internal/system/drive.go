package system

// Drive is one of Windows' drive letters.
type Drive struct {
	Letter string // `C:`
	Remote bool   // a network share
}
