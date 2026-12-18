package phpmove

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestRejectCrossFilesystemBeforeSourceWrites(t *testing.T) {
	base, err := os.Stat("/")
	if err != nil {
		t.Fatal(err)
	}
	other, err := os.Stat("/dev/shm")
	if err != nil {
		t.Skip("no second filesystem")
	}
	if base.Sys().(*syscall.Stat_t).Dev == other.Sys().(*syscall.Stat_t).Dev {
		t.Skip("no second filesystem")
	}
	name := filepath.Join(t.TempDir(), "source.php")
	if err := os.WriteFile(name, []byte("source unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := os.OpenRoot("/")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	p := &Plan{Changes: []Change{{From: strings.TrimPrefix(name, "/"), To: "dev/shm/new-parent/file.php"}}}
	if err := validateFilesystem(r, p, "."); err == nil || !strings.Contains(err.Error(), "cross-filesystem") {
		t.Fatal(err)
	}
	got, err := os.ReadFile(name)
	if err != nil || string(got) != "source unchanged" {
		t.Fatalf("source changed: %q %v", got, err)
	}
}

func TestExternalJournalOnOtherFilesystemAppliesAndPreservesRecovery(t *testing.T) {
	journal, err := os.MkdirTemp("/dev/shm", "sf-move-test-")
	if err != nil {
		t.Skip("no writable second filesystem")
	}
	t.Cleanup(func() { _ = os.RemoveAll(journal) })
	root := fixture(t)
	projectInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	journalInfo, err := os.Stat(journal)
	if err != nil {
		t.Fatal(err)
	}
	if projectInfo.Sys().(*syscall.Stat_t).Dev == journalInfo.Sys().(*syscall.Stat_t).Dev {
		t.Skip("no second filesystem")
	}
	p := plan(t, root, "src/Old", "src/New")
	receipt, err := ApplyWithJournal(p, false, journal)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(t, root, "src/New/Foo.php"), `namespace App\New;`) {
		t.Fatal("source was not moved")
	}
	if _, err := os.Stat(filepath.Join(receipt.Transaction, "plan.json")); err != nil {
		t.Fatal("external recovery plan missing", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".sf-move")); !os.IsNotExist(err) {
		t.Fatalf("project journal was created: %v", err)
	}
}

func TestProjectLockSerializesMovesWithDifferentJournalDirectories(t *testing.T) {
	root := fixture(t)
	p := plan(t, root, "src/Old", "src/New")
	otherJournal := filepath.Join(t.TempDir(), "state")
	attempted := false
	_, err := applyWithJournal(p, false, filepath.Join(t.TempDir(), "state"), func(n int) error {
		if n == 1 {
			attempted = true
			if _, err := ApplyWithJournal(p, false, otherJournal); err == nil || !strings.Contains(err.Error(), "project move lock") {
				t.Fatalf("parallel move was not blocked by project identity: %v", err)
			}
		}
		return nil
	})
	if err != nil || !attempted {
		t.Fatalf("first move failed: %v (parallel attempt: %v)", err, attempted)
	}
}
