//go:build !linux

package openddl

import "os"

func limitMemory() error             { return nil }
func peakKiB(*os.ProcessState) int64 { return -1 }
