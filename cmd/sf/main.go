package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/sofia-ctx/sofia/internal/calllog"
	"github.com/sofia-ctx/sofia/internal/cli"
)

// Do not treat every redirected terminal command as an agent session.
// Preserve explicit preferences and the public SDK's default behavior.
func agentFooterDefault() {
	if os.Getenv("SOFIA_FOOTER") == "" && calllog.Source() == "agent" &&
		(calllog.SessionID() != "" || os.Getenv("SOFIA_SOURCE") == "agent" || os.Getenv("CLAUDECODE") == "1") {
		_ = os.Setenv("SOFIA_FOOTER", "off")
	}
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--machine" {
		os.Exit(machine(os.Args[2:], os.Stdout))
	}
	agentFooterDefault()
	// Graft discovered plugins onto the command tree before dispatch. Reads
	// the cached metadata index, so this doesn't fork any plugin.
	cli.AttachPlugins()
	if err := calllog.Run(cli.RootCmd, ""); err != nil {
		if !alreadyReported(err) {
			fmt.Fprintln(os.Stderr, "error:", err)
		}
		os.Exit(statusCode(err))
	}
}

type exitCoder interface{ ExitCode() int }
type reportedError interface{ AlreadyReported() bool }

func alreadyReported(err error) bool {
	var reported reportedError
	return errors.As(err, &reported) && reported.AlreadyReported()
}

func statusCode(err error) int {
	var coded exitCoder
	if errors.As(err, &coded) {
		code := coded.ExitCode()
		if code > 0 && code <= 255 {
			return code
		}
	}
	return 1
}
