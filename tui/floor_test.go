package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/datapointchris/gotermboard/floortest"

	"github.com/datapointchris/projects/model"
	"github.com/datapointchris/projects/service"
	"github.com/datapointchris/projects/store/sqlite"
)

func TestTheTUIMeetsTheFloor(t *testing.T) {
	floortest.Check(t, floorBoard(t), floortest.Has{Views: true, List: true})
}

func floorBoard(t *testing.T) *App {
	database, err := sqlite.Open(t.Context(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	b := service.New(sqlite.New(database))
	description := "The work this board is opened on."
	project, err := b.CreateProject(model.CreateProject{Name: "work", Description: &description})
	if err != nil {
		t.Fatal(err)
	}
	note := strings.Repeat("A note long enough to wrap across the pane. ", 12)
	for _, title := range []string{"write the plan", "build the store"} {
		if _, err := b.CreateItem(model.CreateProjectItem{Title: title, Notes: &note, ProjectIDs: []string{project.ID}}); err != nil {
			t.Fatal(err)
		}
	}

	board := NewApp(b, Where{DatabasePath: ":memory:"})
	board.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	if err := board.Read(); err != nil {
		t.Fatal(err)
	}
	return board
}
