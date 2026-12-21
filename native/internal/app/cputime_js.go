package app

// Browsers do not report per-process CPU time.
func cpuTime() int64 { return 0 }
