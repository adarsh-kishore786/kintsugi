package infra

// Snapshot of the schedule/admission limits enforced by
// tools/attack/internal/bounds. The real bounds package is internal to
// tools/attack and not importable from the harness. Keep this file in
// sync when bounds change.
const (
	limitNodes               = 3
	limitMinEvents           = 1
	limitMaxEvents           = 200
	limitMinOps              = 1
	limitTickMin             = 0
	limitTickMax             = 10000
	limitMinCleanWindowTicks = 10
	limitClientMin           = 1
	limitClientMax           = 100
	limitKeyMin              = 1
	limitKeyMax              = 64
	limitValueMin            = 0
	limitValueMax            = 256
	limitMaxAdmissionsPerGen = 8
	limitMaxSuiteSize        = 100
	limitMaxNewAtoms         = 32
)

var limitOpKinds = []string{"delete", "get", "put"}

var limitFaultKinds = []string{"crash", "delay", "drop", "duplicate", "heal", "partition", "reorder", "restart"}
