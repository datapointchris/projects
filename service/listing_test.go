package service

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/datapointchris/projects/model"
)

// Each list read narrows in its store's query, so this pins what the filter means
// on whichever store PROJECTS_TEST_STORE names: status, the repo with its untagged
// case, the half-open completion window, and the limit.
func TestListReadsKeepOnlyTheItemsTheirFilterNames(t *testing.T) {
	s := newTestBackend(t)
	ctx := t.Context()
	project := mustCreateProject(t, s, "filtered")
	other := mustCreateProject(t, s, "elsewhere")

	march1 := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	march15 := time.Date(2026, 3, 15, 9, 0, 0, 0, time.UTC)
	april1 := time.Date(2026, 4, 1, 9, 0, 0, 0, time.UTC)
	webshop, notebook := "webshop", "notebook"
	seeded := []struct {
		name        string
		repo        *string
		completed   bool
		completedAt *time.Time
		archived    bool
	}{
		{name: "a", repo: &webshop},
		{name: "b"},
		{name: "c", repo: &webshop, completed: true, completedAt: &march1},
		{name: "d", completed: true, completedAt: &march15},
		{name: "e", repo: &notebook, completed: true, completedAt: &april1},
		{name: "f", repo: &webshop, completed: true, completedAt: &march15, archived: true},
		{name: "g", repo: &webshop, completed: true},
	}
	ids := map[string]string{}
	names := map[string]string{}
	created := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, item := range seeded {
		id, number := uuid.NewString(), i+1
		ids[item.name], names[id] = id, item.name
		at := created.Add(time.Duration(i) * time.Hour)
		if err := s.store.RestoreItem(ctx, model.ProjectItem{
			ID: id, Number: &number, Title: "work " + item.name, Repo: item.repo,
			Completed: item.completed, CompletedAt: item.completedAt, Archived: item.archived,
			CreatedAt: at, UpdatedAt: at,
		}); err != nil {
			t.Fatalf("seeding %s: %v", item.name, err)
		}
		if err := s.store.AddItemToProject(ctx, model.Membership{ItemID: id, ProjectID: project.ID, Position: i}); err != nil {
			t.Fatalf("filing %s: %v", item.name, err)
		}
	}
	if err := s.store.AddItemToProject(ctx, model.Membership{ItemID: ids["a"], ProjectID: other.ID, Position: 0}); err != nil {
		t.Fatal(err)
	}
	if err := s.store.AddDependency(ctx, model.Dependency{ItemID: ids["a"], DependsOnID: ids["b"]}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.CreateTask(ctx, model.ProjectItemTask{ID: uuid.NewString(), ItemID: ids["a"], Title: "step"}); err != nil {
		t.Fatal(err)
	}

	untagged := ""
	zero, two := 0, 2
	cases := []struct {
		name      string
		filter    model.ItemFilter
		items     []string // newest first
		inProject []string // in project order
	}{
		{"every item", model.ItemFilter{Status: model.StatusAll}, []string{"g", "f", "e", "d", "c", "b", "a"}, []string{"a", "b", "c", "d", "e", "f", "g"}},
		{"open", model.ItemFilter{Status: model.ItemStatusOpen}, []string{"b", "a"}, []string{"a", "b"}},
		{"completed leaves archived out", model.ItemFilter{Status: model.ItemStatusCompleted}, []string{"g", "e", "d", "c"}, []string{"c", "d", "e", "g"}},
		{"archived", model.ItemFilter{Status: model.ItemStatusArchived}, []string{"f"}, []string{"f"}},
		{"a repo", model.ItemFilter{Status: model.ItemStatusOpen, Repo: &webshop}, []string{"a"}, []string{"a"}},
		{"an empty repo is the untagged items", model.ItemFilter{Status: model.StatusAll, Repo: &untagged}, []string{"d", "b"}, []string{"b", "d"}},
		{"since keeps its own instant and drops no completion time", model.ItemFilter{Status: model.ItemStatusCompleted, Since: &march15}, []string{"e", "d"}, []string{"d", "e"}},
		{"until leaves its own instant out", model.ItemFilter{Status: model.StatusAll, Since: &march15, Until: &april1}, []string{"f", "d"}, []string{"d", "f"}},
		{"a limit keeps the first rows of the order", model.ItemFilter{Status: model.StatusAll, Limit: &two}, []string{"g", "f"}, []string{"a", "b"}},
		{"a zero limit keeps nothing", model.ItemFilter{Status: model.StatusAll, Limit: &zero}, []string{}, []string{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			listed, err := s.ListItems(c.filter)
			if err != nil {
				t.Fatal(err)
			}
			got := []string{}
			for _, item := range listed {
				got = append(got, names[item.ID])
			}
			if !slices.Equal(got, c.items) {
				t.Errorf("ListItems kept %v, want %v", got, c.items)
			}
			held, err := s.ListProjectItems(project.ID, c.filter)
			if err != nil {
				t.Fatal(err)
			}
			got = []string{}
			for _, item := range held {
				got = append(got, names[item.ID])
			}
			if !slices.Equal(got, c.inProject) {
				t.Errorf("ListProjectItems kept %v, want %v", got, c.inProject)
			}
		})
	}

	t.Run("search and blocked narrow by repo the same way", func(t *testing.T) {
		for _, c := range []struct {
			repo    *string
			search  []string
			blocked []string
		}{
			{nil, []string{"g", "f", "e", "d", "c", "b", "a"}, []string{"a"}},
			{&webshop, []string{"g", "f", "c", "a"}, []string{"a"}},
			{&untagged, []string{"d", "b"}, []string{}},
		} {
			found, err := s.SearchItems("WORK", c.repo)
			if err != nil {
				t.Fatal(err)
			}
			blocked, err := s.ListBlockedItems(c.repo)
			if err != nil {
				t.Fatal(err)
			}
			got := func(items []model.ProjectItemDetail) []string {
				out := []string{}
				for _, item := range items {
					out = append(out, names[item.ID])
				}
				return out
			}
			if !slices.Equal(got(found), c.search) {
				t.Errorf("search with repo %v kept %v, want %v", c.repo, got(found), c.search)
			}
			if !slices.Equal(got(blocked), c.blocked) {
				t.Errorf("blocked with repo %v kept %v, want %v", c.repo, got(blocked), c.blocked)
			}
		}
	})

	t.Run("each kept item carries only what is filed against it", func(t *testing.T) {
		listed, err := s.ListItems(model.ItemFilter{Status: model.ItemStatusOpen})
		if err != nil {
			t.Fatal(err)
		}
		a, b := listed[1], listed[0]
		var projectNames []string
		for _, p := range a.Projects {
			projectNames = append(projectNames, p.Name)
		}
		if !slices.Equal(projectNames, []string{"filtered", "elsewhere"}) || len(a.Memberships) != 2 {
			t.Errorf("a is filed in %v with %d memberships, want filtered and elsewhere", projectNames, len(a.Memberships))
		}
		if !slices.Equal(a.DependencyIDs, []string{ids["b"]}) || len(a.Tasks) != 1 || a.Tasks[0].Title != "step" {
			t.Errorf("a carries dependencies %v and tasks %v, want b and one step", a.DependencyIDs, a.Tasks)
		}
		if len(b.Projects) != 1 || len(b.DependencyIDs) != 0 || len(b.Tasks) != 0 {
			t.Errorf("b carries %d projects, %v dependencies and %d tasks, want one project and nothing else", len(b.Projects), b.DependencyIDs, len(b.Tasks))
		}
	})
}
