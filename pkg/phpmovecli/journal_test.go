package phpmovecli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sofia-ctx/sofia/pkg/phpmove"
)

func TestCLIExternalJournalLeavesNoProjectMetadata(t *testing.T) {
	root := cliFixture(t)
	plan := filepath.Join(t.TempDir(), "move.json")
	if _, err := execute(root, "plan", "src/Foo.php", "src/New/Foo.php", "--out", plan); err != nil {
		t.Fatal(err)
	}
	journal := filepath.Join(t.TempDir(), "recovery")
	out, err := execute(root, "apply", plan, "--journal-dir", journal)
	if err != nil {
		t.Fatal(err)
	}
	var receipt phpmove.Receipt
	if err := json.Unmarshal([]byte(out), &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.Status != "applied" || !strings.HasPrefix(receipt.Transaction, journal+string(filepath.Separator)) {
		t.Fatal(out)
	}
	if _, err := os.Stat(filepath.Join(root, ".sf-move")); !os.IsNotExist(err) {
		t.Fatalf("project journal exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "src/New/Foo.php")); err != nil {
		t.Fatal(err)
	}
}

func TestApplyHelpDescribesExternalJournalWithoutRootResolution(t *testing.T) {
	cmd := NewCommand(func(string) (string, error) { t.Fatal("help resolved project root"); return "", nil })
	var out strings.Builder
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"apply", "--help"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "--journal-dir") {
		t.Fatal(out.String())
	}
}
