package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/sofia-ctx/sofia/internal/calllog"
)

// Some built-ins and external plugins write directly to OS streams. Only
// the child dispatches and records the original command (including log_args).
func machine(args []string, out io.Writer) int {
	if len(args) == 0 || args[0] == "--machine" {
		return emitResponse(out, 64, nil, []byte("usage: sf --machine COMMAND [args]"))
	}
	path, err := os.Executable()
	if err != nil {
		return emitResponse(out, 1, nil, []byte("cannot locate sf"))
	}
	child := exec.Command(path, args...)
	child.Stdin = os.Stdin
	child.Env = append(os.Environ(), "SOFIA_SOURCE="+calllog.Source(), "SOFIA_FORMAT=json", "SOFIA_FOOTER=off")
	stdout, stderr := capture{limit: 64 << 20}, capture{limit: 1 << 20}
	child.Stdout, child.Stderr = &stdout, &stderr
	code := 0
	if err = child.Run(); err != nil {
		var status *exec.ExitError
		if !errors.As(err, &status) || status.ExitCode() < 1 {
			return emitResponse(out, 1, nil, []byte("sf could not start or was interrupted"))
		}
		code = status.ExitCode()
	}
	if stdout.overflow || stderr.overflow {
		return emitResponse(out, max(1, code), nil, []byte("machine output exceeds 64 MiB stdout or 1 MiB stderr; narrow the request"))
	}
	return emitResponse(out, code, stdout.buf.Bytes(), stderr.buf.Bytes())
}

type capture struct {
	buf      bytes.Buffer
	limit    int
	overflow bool
}

func (c *capture) Write(p []byte) (int, error) {
	if c.overflow || len(p) > c.limit-c.buf.Len() {
		c.overflow = true
		return len(p), nil
	}
	return c.buf.Write(p)
}

func emitResponse(w io.Writer, code int, stdout, stderr []byte) int {
	result := struct {
		Exit       int             `json:"exit"`
		Data       json.RawMessage `json:"data,omitempty"`
		Text       string          `json:"text,omitempty"`
		Diagnostic string          `json:"diagnostic,omitempty"`
	}{Exit: code, Diagnostic: strings.TrimSpace(string(stderr))}
	if json.Valid(stdout) {
		result.Data = stdout
	} else {
		result.Text = string(stdout)
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if enc.Encode(result) != nil {
		return 1
	}
	return code
}
