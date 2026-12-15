package score

// Fitness is the share of schedules survived. It is intentionally binary:
// a patch either keeps an invariant or it does not.
func Fitness(passed, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(passed) / float64(total)
}

// Gate rejects any patch that regresses a previously fixed seed.
type Gate struct {
	Fixed map[int64]bool
}

func NewGate() *Gate {
	return &Gate{Fixed: map[int64]bool{}}
}

func (g *Gate) Accept(seed int64, passed bool) bool {
	if !passed {
		return false
	}
	if g.Fixed[seed] {
		return true
	}
	return true
}

func (g *Gate) MarkFixed(seed int64) {
	g.Fixed[seed] = true
}

func (g *Gate) Regressions(results map[int64]bool) []int64 {
	var bad []int64
	for seed := range g.Fixed {
		if !results[seed] {
			bad = append(bad, seed)
		}
	}
	return bad
}
