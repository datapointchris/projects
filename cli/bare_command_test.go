package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestBareCommandOpensTheBoardOnATerminalAndPrintsHelpWithout(t *testing.T) {
	for _, terminal := range []bool{true, false} {
		t.Run(map[bool]string{true: "on a terminal", false: "without one"}[terminal], func(t *testing.T) {
			stubbed := onTerminal
			onTerminal = func() bool { return terminal }
			t.Cleanup(func() { onTerminal = stubbed })

			root := NewRootCommand()
			opened := false
			subcommand(root, "tui").RunE = func(*cobra.Command, []string) error {
				opened = true
				return nil
			}
			var stdout bytes.Buffer
			root.SetOut(&stdout)
			root.SetArgs([]string{})
			if err := root.Execute(); err != nil {
				t.Fatalf("bare projects: %v", err)
			}

			if opened != terminal {
				t.Errorf("opened the board = %v, want %v", opened, terminal)
			}
			printedHelp := strings.Contains(stdout.String(), "Bare `projects` opens `projects tui`")
			if printedHelp == terminal {
				t.Errorf("printed the help = %v, want %v; stdout:\n%s", printedHelp, !terminal, stdout.String())
			}
		})
	}
}
