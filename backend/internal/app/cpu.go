package app

import (
	"os"
	"runtime"
)

// cpuAttrs are the log attributes that say how many CPUs the process uses.
// gomaxprocs is what the runtime took from the container's CPU limit; the two
// variables are there because either can override it.
func cpuAttrs() []any {
	procs := runtime.GOMAXPROCS(0) //nolint:forbidigo // 0 reads the value, it sets nothing
	return []any{"gomaxprocs", procs, "gomaxprocs_env", os.Getenv("GOMAXPROCS"), "godebug_env", os.Getenv("GODEBUG")}
}
