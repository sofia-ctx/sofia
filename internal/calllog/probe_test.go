package calllog

import (
	"os"
	"testing"
)

func TestProbeDoesNotAddHistory(t *testing.T) {
	t.Setenv("SOFIA_LOG_DIR", t.TempDir())
	if err := CheckAppend(); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(Path()); err != nil || st.Size() != 0 {
		t.Fatal("unexpected history")
	}
	if err := os.Remove(Path()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(Path(), 0700); err != nil {
		t.Fatal(err)
	}
	if CheckAppend() == nil {
		t.Fatal("directory accepted as call log")
	}
}
