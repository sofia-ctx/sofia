package phpmove

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestExternalJournalMovesFilesWithoutProjectMetadata(t *testing.T) {
	root := fixture(t)
	p := plan(t, root, "src/Old", "src/New")
	original, err := Encode(p)
	if err != nil {
		t.Fatal(err)
	}
	journal := filepath.Join(t.TempDir(), "recovery")
	receipt, err := ApplyWithJournal(p, false, journal)
	if err != nil {
		t.Fatal(err)
	}
	if !containsPath(journal, receipt.Transaction) || receipt.Status != "applied" {
		t.Fatalf("wrong journal receipt: %+v", receipt)
	}
	if _, err := os.Stat(filepath.Join(root, ".sf-move")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("project metadata was created: %v", err)
	}
	assertNoProjectMoveState(t, root)
	if _, err := os.Stat(filepath.Join(root, "src/Old")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("old source remains: %v", err)
	}
	if got := read(t, root, "src/New/Foo.php"); !strings.Contains(got, `namespace App\New;`) {
		t.Fatal(got)
	}
	if got := read(t, root, "src/Client.php"); !strings.Contains(got, `use App\New\{Foo, Peer};`) {
		t.Fatal(got)
	}
	if got := read(t, receipt.Transaction, "plan.json"); got != string(original) {
		t.Fatal("recovery plan no longer contains the reviewed paths and bytes")
	}
	if got, _ := Encode(p); !reflect.DeepEqual(got, original) {
		t.Fatal("applying changed the original plan")
	}
	for i, change := range p.Changes {
		if got := read(t, receipt.Transaction, fmt.Sprintf("before-%d", i)); got != string(change.Before) {
			t.Fatalf("recovery bytes lost for %s", change.From)
		}
	}
	info, err := os.Stat(journal)
	if err != nil || info.Mode().Perm() != 0700 {
		t.Fatalf("journal is not private: %v %v", info, err)
	}
}

func TestExternalJournalRollbackAtEveryMutation(t *testing.T) {
	mutations := 0
	root := fixture(t)
	p := plan(t, root, "src/Old", "src/New")
	if _, err := applyWithJournal(p, false, filepath.Join(t.TempDir(), "state"), func(n int) error { mutations = n; return nil }); err != nil {
		t.Fatal(err)
	}
	for fail := 1; fail <= mutations; fail++ {
		t.Run(fmt.Sprint(fail), func(t *testing.T) {
			root := fixture(t)
			p := plan(t, root, "src/Old", "src/New")
			journal := filepath.Join(t.TempDir(), "state")
			_, err := applyWithJournal(p, false, journal, func(n int) error {
				if n == fail {
					return errors.New("injected I/O failure")
				}
				return nil
			})
			if err == nil || !strings.Contains(err.Error(), "was rolled back") {
				t.Fatal(err)
			}
			for _, change := range p.Changes {
				if read(t, root, change.From) != string(change.Before) {
					t.Fatalf("source was not restored: %s", change.From)
				}
			}
			if _, err := os.Stat(filepath.Join(root, "src/New")); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("destination remains: %v", err)
			}
			if _, err := os.Stat(filepath.Join(journal, "lock")); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("lock remains after successful rollback: %v", err)
			}
			assertNoProjectMoveState(t, root)
		})
	}
}

func assertNoProjectMoveState(t *testing.T, root string) {
	t.Helper()
	if err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(entry.Name(), ".sf-move") {
			t.Errorf("temporary move state left in project: %s", name)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestExternalJournalRejectsUnsafeDirectoriesBeforeSourceWrites(t *testing.T) {
	for _, kind := range []string{"inside", "same", "symlink_inside", "symlink_leaf", "public", "missing_parent", "legacy_lock"} {
		t.Run(kind, func(t *testing.T) {
			root := fixture(t)
			p := plan(t, root, "src/Old", "src/New")
			before := read(t, root, "src/Old/Foo.php")
			journal := filepath.Join(t.TempDir(), "recovery")
			switch kind {
			case "inside":
				journal = filepath.Join(root, ".sf-move")
			case "same":
				journal = root
			case "symlink_inside":
				if err := os.Symlink(root, journal); err != nil {
					t.Fatal(err)
				}
				journal = filepath.Join(journal, "state")
			case "symlink_leaf":
				if err := os.Symlink(t.TempDir(), journal); err != nil {
					t.Fatal(err)
				}
			case "public":
				if err := os.Mkdir(journal, 0755); err != nil {
					t.Fatal(err)
				}
			case "missing_parent":
				journal = filepath.Join(journal, "missing", "state")
			case "legacy_lock":
				put(t, root, ".sf-move/lock", "unfinished transaction")
			}
			if _, err := ApplyWithJournal(p, false, journal); err == nil {
				t.Fatal("accepted unsafe journal")
			}
			if read(t, root, "src/Old/Foo.php") != before {
				t.Fatal("source changed")
			}
			if _, err := os.Stat(filepath.Join(root, "src/New")); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("destination was created: %v", err)
			}
		})
	}
}

func TestExternalJournalRetainsRecoveryLockAfterConcurrentEdit(t *testing.T) {
	root := fixture(t)
	p := plan(t, root, "src/Old", "src/New")
	journal := filepath.Join(t.TempDir(), "state")
	_, err := applyWithJournal(p, false, journal, func(_ int) error {
		if _, err := os.Stat(filepath.Join(root, "src/New/Foo.php")); err == nil {
			put(t, root, "src/New/Foo.php", "external edit")
			return errors.New("injected failure")
		}
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "rollback incomplete") || !strings.Contains(err.Error(), journal) {
		t.Fatal(err)
	}
	if read(t, root, "src/New/Foo.php") != "external edit" {
		t.Fatal("concurrent edit was lost")
	}
	if _, err := os.Stat(filepath.Join(journal, "lock")); err != nil {
		t.Fatal("recovery lock was lost")
	}
	if _, err := ApplyWithJournal(p, false, journal); err == nil || !strings.Contains(err.Error(), "cannot acquire move lock") {
		t.Fatal("accepted unfinished transaction", err)
	}
}
