package quality

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeStore(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestCleanStorePasses(t *testing.T) {
	dir := writeStore(t, map[string]string{
		"store.go": "package store\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n",
	})
	if issues := CheckStore(dir, nil); len(issues) != 0 {
		t.Fatalf("clean store rejected: %v", issues)
	}
}

func TestBans(t *testing.T) {
	dir := writeStore(t, map[string]string{
		"store.go": `package store

import (
	"fmt"
	"time"
)

// a comment
func Now() int64 { return time.Now().Unix() }

func Print() { fmt.Println("x") }
`,
	})
	issues := strings.Join(CheckStore(dir, nil), "\n")
	for _, want := range []string{"comment banned", "banned import \"fmt\"", "banned import \"time\""} {
		if !strings.Contains(issues, want) {
			t.Errorf("missing %q in:\n%s", want, issues)
		}
	}
}

func TestComplexityAndDuplicate(t *testing.T) {
	body := func(name string) string {
		return "func " + name + "(x int) int {\n\tif x > 1 {\n\t\tif x > 2 {\n\t\t\tif x > 3 {\n\t\t\t\tif x > 4 {\n\t\t\t\t\tif x > 5 {\n\t\t\t\t\t\tif x > 6 {\n\t\t\t\t\t\t\tif x > 7 {\n\t\t\t\t\t\t\t\treturn 1\n\t\t\t\t\t\t\t}\n\t\t\t\t\t\t}\n\t\t\t\t\t}\n\t\t\t\t}\n\t\t\t}\n\t\t}\n\t}\n\treturn 0\n}\n"
	}
	dir := writeStore(t, map[string]string{"store.go": "package store\n\n" + body("A") + "\n" + body("B")})
	issues := strings.Join(CheckStore(dir, nil), "\n")
	if !strings.Contains(issues, "cyclomatic complexity") {
		t.Errorf("missing complexity issue:\n%s", issues)
	}
	if !strings.Contains(issues, "duplicate body") {
		t.Errorf("missing duplicate issue:\n%s", issues)
	}
}
