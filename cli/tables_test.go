package cli

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// A project named with an escape sequence is offered without it, and picking what was
// offered files under the stored name. A project whose own name reads the same keeps it.
func TestAProjectOfferedWithoutItsControlsResolvesToItsStoredName(t *testing.T) {
	const hostile = "Garden\x1b]52;c;ZWNobw==\a"
	for _, test := range []struct {
		names []string
		want  string
	}{
		{[]string{hostile, "Kitchen"}, hostile},
		{[]string{hostile, "Garden"}, "Garden"},
	} {
		if got, err := projectRef(test.names)("garden"); err != nil || got != test.want {
			t.Errorf("of %q, garden resolved to %q (%v), want %q", test.names, got, err, test.want)
		}
	}
}

// A title too long for the terminal is cut, and every other cell stays whole, so
// a row fits on one line with its number at the end.
func TestALongTitleIsCutToTheTerminalWidthAndTheNumberStaysWhole(t *testing.T) {
	long := strings.Repeat("Make the long title wrap past every column ", 3)
	rows := [][]string{
		{"STATUS", "TITLE", "NUMBER"},
		{"open", "Short", "12"},
		{"completed", long, "1234"},
	}
	const width = 60

	fitColumn(rows, 1, width)

	if got := rows[1][1]; got != "Short" {
		t.Errorf("a title that fits was changed to %q", got)
	}
	if got := rows[2][1]; !strings.HasSuffix(got, "…") {
		t.Errorf("the long title %q does not end in …", got)
	}
	for _, row := range rows {
		line := 0
		for _, cell := range row {
			line += ansi.StringWidth(cell)
		}
		line += columnGap * (len(row) - 1)
		if line > width {
			t.Errorf("row %q takes %d columns of %d", row, line, width)
		}
	}
	if rows[2][2] != "1234" || rows[2][0] != "completed" {
		t.Errorf("a cell beside the title was changed: %q", rows[2])
	}
}
