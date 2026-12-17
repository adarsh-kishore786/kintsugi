package verify

import (
	"io"

	"github.com/adarsh-kishore786/kintsugi/tools/verify/internal"
)

type Trace = internal.Trace
type Entry = internal.Entry

// ParseTrace decodes a JSONL trace from r.
func ParseTrace(r io.Reader) (Trace, error) {
	return internal.ParseTrace(r)
}

// LoadTrace reads and decodes a JSONL trace file.
func LoadTrace(path string) (Trace, error) {
	return internal.LoadTrace(path)
}
