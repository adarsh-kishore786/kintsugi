package infra

import (
	"fmt"
	"testing"
)

func TestAtomLedgerNoveltyAndPersistence(t *testing.T) {
	dir := t.TempDir()
	l := loadAtomLedger(dir)
	fresh := l.observe([]string{"trace:ack", "op:put:clean:ack"})
	if len(fresh) != 2 {
		t.Fatalf("fresh = %v", fresh)
	}
	if err := l.save(); err != nil {
		t.Fatal(err)
	}
	l2 := loadAtomLedger(dir)
	fresh = l2.observe([]string{"trace:ack", "trace:send"})
	if len(fresh) != 1 || fresh[0] != "trace:send" {
		t.Fatalf("fresh after reload = %v", fresh)
	}
	var many []string
	for i := 0; i < 50; i++ {
		many = append(many, fmt.Sprintf("atom:%02d", i))
	}
	if got := l2.observe(many); len(got) != limitMaxNewAtoms {
		t.Fatalf("capped fresh = %d, want %d", len(got), limitMaxNewAtoms)
	}
}
