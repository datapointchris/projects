package cli

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/charmbracelet/x/ansi"
	"golang.org/x/term"

	"github.com/datapointchris/projects/api/wire"
	"github.com/datapointchris/projects/model"
)

// columnGap is the spaces between two columns of a table.
const columnGap = 2

// fallbackWidth is the width a table fits where stdout is a terminal that reports
// no size, which is the width x/term itself assumes.
const fallbackWidth = 80

// tableWidth is the width a table on out fits: the width its terminal reports,
// fallbackWidth where that terminal reports none, and 0 where out is no terminal.
// A pipe or a file has no line to wrap on, so it gets every cell whole.
func tableWidth(out io.Writer) int {
	file, ok := out.(*os.File)
	if !ok || !term.IsTerminal(int(file.Fd())) {
		return 0
	}
	if width, _, err := term.GetSize(int(file.Fd())); err == nil && width > 0 {
		return width
	}
	return fallbackWidth
}

// printTable lays rows out in aligned columns, the first row being the header.
// On a terminal the cell in column fit is cut with … to what the width leaves
// after the other columns. A row never wraps, so a long title cannot push the
// number after it onto a line of its own.
func printTable(out io.Writer, rows [][]string, fit int) {
	if width := tableWidth(out); width > 0 {
		fitColumn(rows, fit, width)
	}
	tw := tabwriter.NewWriter(out, 0, 4, columnGap, ' ', 0)
	for _, row := range rows {
		_, _ = fmt.Fprintln(tw, strings.Join(row, "\t"))
	}
	_ = tw.Flush()
}

// fitColumn cuts each cell in column fit to the room a line of width leaves
// once every other column takes its widest cell and its gap.
func fitColumn(rows [][]string, fit, width int) {
	if len(rows) == 0 {
		return
	}
	columns := len(rows[0])
	taken := columnGap * (columns - 1)
	for column := range columns {
		if column == fit {
			continue
		}
		widest := 0
		for _, row := range rows {
			widest = max(widest, ansi.StringWidth(row[column]))
		}
		taken += widest
	}
	room := max(width-taken, 1)
	for _, row := range rows {
		row[fit] = ansi.Truncate(row[fit], room, "…")
	}
}

// printProjectsTable leads with the name, which is how a person addresses a
// project. The UUID stays in --json and `projects show`, because 36 characters of
// it push a row past an 80-column terminal. REPOS is the column a narrow terminal
// cuts, because it is last and the rest identify the project.
func printProjectsTable(out io.Writer, projects []wire.ProjectWithItemCount, withStatus bool) {
	if len(projects) == 0 {
		_, _ = fmt.Fprintln(out, "No projects yet. Create one with `projects create --name ...`.")
		return
	}
	header := []string{"NAME", "KIND", "OPEN", "DONE", "ITEMS", "POS", "REPOS"}
	if withStatus {
		header = slices.Insert(header, 2, "STATUS")
	}
	rows := [][]string{header}
	for _, p := range projects {
		fields := []string{p.Name, p.Kind}
		if withStatus {
			fields = append(fields, p.Status)
		}
		fields = append(fields, strconv.Itoa(p.OpenCount), strconv.Itoa(p.CompletedCount), strconv.Itoa(p.ItemCount),
			strconv.Itoa(p.Position), repoList(p.Repos))
		rows = append(rows, fields)
	}
	printTable(out, rows, len(header)-1)
}

func printProjectDetail(out io.Writer, p wire.ProjectWithItemCount, items []wire.ProjectItemInProject) {
	_, _ = fmt.Fprintf(out, "%s\n", p.Name)
	_, _ = fmt.Fprintf(out, "  id:        %s\n", p.ID)
	if d := text(p.Description); d != "" {
		_, _ = fmt.Fprintf(out, "  desc:      %s\n", d)
	}
	_, _ = fmt.Fprintf(out, "  kind:      %s\n", p.Kind)
	_, _ = fmt.Fprintf(out, "  status:    %s%s\n", p.Status, closedSuffix(p.Project))
	if reason := text(p.StatusReason); reason != "" {
		_, _ = fmt.Fprintf(out, "  reason:    %s\n", reason)
	}
	_, _ = fmt.Fprintf(out, "  position:  %d\n", p.Position)
	_, _ = fmt.Fprintf(out, "  repos:     %s\n", repoList(p.Repos))
	_, _ = fmt.Fprintf(out, "  items:     %d (%d open, %d done)\n", p.ItemCount, p.OpenCount, p.CompletedCount)

	_, _ = fmt.Fprintf(out, "\nItems (%d):\n", len(items))
	if len(items) == 0 {
		_, _ = fmt.Fprintln(out, "  (none)")
		return
	}
	printProjectItemsTable(out, items)
}

func printProjectItemsTable(out io.Writer, items []wire.ProjectItemInProject) {
	if len(items) == 0 {
		_, _ = fmt.Fprintln(out, "No items.")
		return
	}
	rows := [][]string{{"  #", "STATUS", "TITLE", "ID"}}
	for _, it := range items {
		rows = append(rows, []string{"  " + strconv.Itoa(it.Position), it.Status, it.Title, handle(it.Number, it.ID)})
	}
	printTable(out, rows, 2)
}

func printItemsTable(out io.Writer, items []wire.ProjectItem) {
	if len(items) == 0 {
		_, _ = fmt.Fprintln(out, "No items.")
		return
	}
	rows := [][]string{{"STATUS", "TITLE", "ID"}}
	for _, it := range items {
		rows = append(rows, []string{it.Status, it.Title, handle(it.Number, it.ID)})
	}
	printTable(out, rows, 1)
}

// printQueueTable is the focus project's queue. Every row is open and in the one
// project named above it, so neither a status nor a project column is printed.
func printQueueTable(out io.Writer, items []wire.ProjectItem) {
	rows := [][]string{{"TITLE", "ID"}}
	for _, it := range items {
		rows = append(rows, []string{it.Title, handle(it.Number, it.ID)})
	}
	printTable(out, rows, 0)
}

func printItemDetail(out io.Writer, d wire.ProjectItemDetail, tasks []wire.ProjectItemTask, blockers []wire.ProjectItem) {
	_, _ = fmt.Fprintf(out, "%s\n", d.Title)
	_, _ = fmt.Fprintf(out, "  id:       %s\n", handle(d.Number, d.ID))
	_, _ = fmt.Fprintf(out, "  status:   %s\n", d.Status)
	if r := text(d.Repo); r != "" {
		_, _ = fmt.Fprintf(out, "  repo:     %s\n", r)
	}
	if n := text(d.Notes); n != "" {
		_, _ = fmt.Fprintf(out, "  notes:    %s\n", n)
	}
	names := make([]string, 0, len(d.Projects))
	for _, p := range d.Projects {
		names = append(names, p.Name)
	}
	_, _ = fmt.Fprintf(out, "  projects: %s\n", orNone(strings.Join(names, ", ")))

	if len(d.DependsOn) > 0 {
		_, _ = fmt.Fprintf(out, "\nDepends on (%d):\n", len(d.DependsOn))
		for _, dependency := range d.DependsOn {
			_, _ = fmt.Fprintf(out, "  %s %s %s\n", statusMark(dependency.Status), handle(dependency.Number, dependency.ID), dependency.Title)
		}
	}

	_, _ = fmt.Fprintf(out, "\nTasks (%d):\n", len(tasks))
	if len(tasks) == 0 {
		_, _ = fmt.Fprintln(out, "  (none)")
	} else {
		printTasksTable(out, tasks)
	}

	if len(blockers) > 0 {
		_, _ = fmt.Fprintf(out, "\nBlocked by (%d):\n", len(blockers))
		for _, b := range blockers {
			_, _ = fmt.Fprintf(out, "  %s %s\n", handle(b.Number, b.ID), b.Title)
		}
	}
}

func printTasksTable(out io.Writer, tasks []wire.ProjectItemTask) {
	if len(tasks) == 0 {
		_, _ = fmt.Fprintln(out, "No tasks.")
		return
	}
	rows := [][]string{{"  #", "STATUS", "TITLE", "ID"}}
	for _, t := range tasks {
		rows = append(rows, []string{"  " + strconv.Itoa(t.Position), taskState(t), t.Title, t.ID})
	}
	printTable(out, rows, 2)
}

// taskState is the item vocabulary minus archived, which a task cannot be.
func taskState(t wire.ProjectItemTask) string {
	if t.Completed {
		return model.ItemStatusCompleted
	}
	return model.ItemStatusOpen
}

// statusMark draws an item's status as one character: open ○, completed ✓,
// archived ▪.
func statusMark(status string) string {
	switch status {
	case model.ItemStatusArchived:
		return "▪"
	case model.ItemStatusCompleted:
		return "✓"
	default:
		return "○"
	}
}

// handle is an item's number, or the tail of its id where it has none.
func handle(number *int, id string) string {
	if number != nil {
		return strconv.Itoa(*number)
	}
	if len(id) > 8 {
		return id[len(id)-8:]
	}
	return id
}

// itemReference is what a printed command names an item by: its number, or its
// whole id where it has none, because the tail handle shows resolves to nothing.
func itemReference(number *int, id string) string {
	if number != nil {
		return strconv.Itoa(*number)
	}
	return id
}

// closedSuffix dates a terminal status, and is empty for a project with no close.
func closedSuffix(p wire.Project) string {
	if p.ClosedAt == nil {
		return ""
	}
	return " (" + p.ClosedAt.Local().Format(dayLayout) + ")"
}

// repoList renders a project's derived repos, with a dash where its items touch none.
func repoList(repos []string) string {
	if len(repos) == 0 {
		return "—"
	}
	return strings.Join(repos, ",")
}

func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func orNone(s string) string {
	if s == "" {
		return "(none)"
	}
	return s
}
