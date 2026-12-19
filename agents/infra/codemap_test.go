package infra

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCodeMapYAMLCompactAndDeterministic(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	m1, err := codeMapYAML(filepath.Join(root, "store"))
	if err != nil {
		t.Fatal(err)
	}
	m2, _ := codeMapYAML(filepath.Join(root, "store"))
	if m1 != m2 {
		t.Fatal("codemap not deterministic")
	}
	for _, want := range []string{"loc_total:", "name: Put", "recv: Cluster", "name: Step", "files: ["} {
		if !strings.Contains(m1, want) {
			t.Errorf("codemap missing %q:\n%s", want, m1)
		}
	}
	if lines := len(strings.Split(m1, "\n")); lines > 60 {
		t.Errorf("codemap too large for the stub store: %d lines", lines)
	}
}
