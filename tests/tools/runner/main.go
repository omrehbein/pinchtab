package main

import (
	"fmt"
	"io"
	"os"

	"github.com/pinchtab/pinchtab/tests/tools/runner/internal/e2e"
	"github.com/pinchtab/pinchtab/tests/tools/runner/internal/stealth"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(argv []string, stdout, stderr io.Writer) int {
	if len(argv) == 0 || argv[0] == "--help" || argv[0] == "-h" {
		_, _ = fmt.Fprintln(stdout, "Usage: runner <e2e|stealth> [options]")
		return 0
	}

	switch argv[0] {
	case "e2e":
		return e2e.Run(argv[1:], stdout, stderr)
	case "stealth":
		return stealth.Run(argv[1:], stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "runner: unknown subcommand %q\n\n", argv[0])
		_, _ = fmt.Fprintln(stderr, "Use one of:")
		_, _ = fmt.Fprintln(stderr, "  runner e2e --suite basic")
		_, _ = fmt.Fprintln(stderr, "  runner stealth compare report1.json report2.json")
		return 1
	}
}
