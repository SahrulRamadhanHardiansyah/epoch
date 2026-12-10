//go:build !windows

package store

// diskSpace is best-effort on non-Windows builds; the UI hides the readout when
// both values are zero.
func diskSpace(_ string) (free, total int64) { return 0, 0 }
