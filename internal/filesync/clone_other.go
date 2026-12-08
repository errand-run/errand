//go:build !linux && !darwin

package filesync

// cloneFile: no clone here: the file is copied
func cloneFile(from, to string) bool { return false }
