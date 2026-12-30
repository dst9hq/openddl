package openddl

import (
	"os"
	"syscall"
)

func limitMemory() error {
	var r syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_AS, &r); err != nil {
		return err
	}
	r.Cur = min(r.Cur, 3<<30)
	return syscall.Setrlimit(syscall.RLIMIT_AS, &r)
}

func peakKiB(p *os.ProcessState) int64 {
	return p.SysUsage().(*syscall.Rusage).Maxrss
}
