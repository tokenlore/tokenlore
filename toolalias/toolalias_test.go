package toolalias

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tokenlore/tokenlore/protocol"
)

func TestBuiltinUnchanged(t *testing.T) {
	a, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"Bash", "Read", "WebSearch", "Skill"} {
		if got := a.Alias(n); got != n {
			t.Errorf("Alias(%q) = %q", n, got)
		}
	}
}

func TestMCPHiddenStableAndValid(t *testing.T) {
	dir := t.TempDir()
	a, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	x := a.Alias("mcp__kanboard__get_task")
	y := a.Alias("mcp__kanboard__create_task")
	z := a.Alias("mcp__expmcp__exp_content_get")
	if strings.Contains(x, "kanboard") || strings.Contains(x, "get_task") {
		t.Fatalf("Klarname im Alias: %q", x)
	}
	if !protocol.ToolPattern.MatchString(x) {
		t.Fatalf("Alias verletzt ToolPattern: %q", x)
	}
	if x[:15] != y[:15] {
		t.Errorf("gleicher Server, verschiedene Serverteile: %q %q", x, y)
	}
	if x[:15] == z[:15] || x == y {
		t.Errorf("Kollision: %q %q %q", x, y, z)
	}
	b, err := New(dir) // zweiter Lauf: gleicher Schlüssel, gleicher Alias
	if err != nil {
		t.Fatal(err)
	}
	if got := b.Alias("mcp__kanboard__get_task"); got != x {
		t.Errorf("nicht stabil: %q != %q", got, x)
	}
	if c, _ := New(t.TempDir()); c.Alias("mcp__kanboard__get_task") == x {
		t.Error("anderer Schlüssel, gleicher Alias")
	}
	tab, _ := os.ReadFile(filepath.Join(dir, tableFile))
	if strings.Count(string(tab), "mcp__kanboard__get_task") != 1 {
		t.Errorf("Tabelle: %q", tab)
	}
	if fi, _ := os.Stat(filepath.Join(dir, keyFile)); fi.Mode().Perm() != 0o600 {
		t.Errorf("Schlüsselrechte %v", fi.Mode().Perm())
	}
}

func TestNoKeyHidesMCP(t *testing.T) {
	var a *Aliaser
	if got := a.Alias("mcp__kanboard__get_task"); got != Hidden {
		t.Errorf("ohne Schlüssel: %q", got)
	}
	if got := a.Alias("Bash"); got != "Bash" {
		t.Errorf("ohne Schlüssel Bash: %q", got)
	}
}
