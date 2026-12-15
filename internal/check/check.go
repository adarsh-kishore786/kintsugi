package check

import "github.com/adarsh-kishore786/kintsugi/internal/model"

// Check is a deliberately small starter invariant suite. It only looks for
// lost acknowledged writes after a crash; the real suite should add monotonic
// reads, one leader per term, log matching and bounded linearizability.
func Check(trace []model.Entry) model.Verdict {
	acked := map[string]model.Entry{}
	crashed := false

	for _, e := range trace {
		switch e.Kind {
		case "ack":
			acked[e.Key] = e
		case "fault":
			if e.Text == "crash" {
				crashed = true
			}
		case "read":
			if !crashed {
				continue
			}
			a, ok := acked[e.Key]
			if !ok {
				continue
			}
			if e.Value != a.Value {
				return model.Verdict{
					Pass:      false,
					Invariant: "no-lost-acknowledged-write",
					Detail:    "key " + e.Key + " acked as " + a.Value + ", read " + e.Value,
				}
			}
		}
	}

	return model.Verdict{Pass: true}
}
