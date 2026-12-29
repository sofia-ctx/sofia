package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestMachineStreams(t *testing.T) {
	for _, test := range []struct {
		code            int
		data, err, want string
	}{
		{0, "[9007199254740993]", "", `"data":[9007199254740993]`},
		{1, `{"complete":false,"good":42}`, "error: partial\n", `"data":{"complete":false,"good":42}`},
		{64, "", "invalid", `"exit":64`},
		{1, "{broken", "failed", `"text":"{broken"`},
		{0, "{}\n{}\n", "", `"text":"{}\n{}\n"`},
	} {
		var out bytes.Buffer
		code := emitResponse(&out, test.code, []byte(test.data), []byte(test.err))
		if code != test.code || !json.Valid(out.Bytes()) || !strings.Contains(out.String(), test.want) || !strings.Contains(out.String(), strings.TrimSpace(test.err)) {
			t.Fatal(out.String())
		}
	}
	c := capture{limit: 2}
	for _, s := range []string{"ok", "bad"} {
		if n, err := c.Write([]byte(s)); err != nil || n != len(s) {
			t.Fatalf("capture.Write(%q) = %d, %v", s, n, err)
		}
	}
	if !c.overflow || c.buf.String() != "ok" {
		t.Fatal(c)
	}
}
