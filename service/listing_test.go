package service

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/datapointchris/projects/model"
)

// The project list narrows and orders in its store's query, so this pins on either
// store what the filter means and the close order. done-old closed later than
// dropped, though its closing time as SQLite's text sorts earlier. Bravo and alpha
// share a position, and sort by byte rather than by any locale.
func TestTheProjectListKeepsOnlyWhatItsFilterNamesInCloseOrder(t *testing.T) {
	s := newTestBackend(t)
	ctx := t.Context()
	est := time.FixedZone("EST", -5*3600)
	march1 := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	feb1Late := time.Date(2026, 2, 1, 10, 0, 0, 1000, est)
	feb1Early := time.Date(2026, 2, 1, 14, 0, 0, 0, time.UTC)
	reason := "overtaken"
	ids := map[string]string{}
	names := map[string]string{}
	for _, p := range []model.Project{
		{Name: "later", Status: model.StatusActive, Position: 2},
		{Name: "alpha", Status: model.StatusActive, Position: 1},
		{Name: "Bravo", Status: model.StatusActive, Position: 1},
		{Name: "shelved", Status: model.StatusSomeday, Position: 0},
		{Name: "done-old", Status: model.StatusCompleted, Position: 0, ClosedAt: &feb1Late},
		{Name: "dropped", Status: model.StatusDropped, Position: 0, ClosedAt: &feb1Early, StatusReason: &reason},
		{Name: "done-new", Status: model.StatusCompleted, Position: 5, ClosedAt: &march1},
	} {
		p.ID, p.Kind, p.CreatedAt = uuid.NewString(), model.KindLife, march1
		if err := s.store.RestoreProject(ctx, p); err != nil {
			t.Fatalf("seeding %s: %v", p.Name, err)
		}
		ids[p.Name], names[p.ID] = p.ID, p.Name
	}

	webshop, notebook, empty := "webshop", "notebook", ""
	for i, item := range []struct {
		project  string
		repo     *string
		archived bool
	}{
		{project: "alpha", repo: &webshop},
		{project: "done-old", repo: &webshop, archived: true},
		{project: "dropped", repo: &empty},
		{project: "Bravo"},
		{project: "shelved", repo: &notebook},
		{project: "shelved"},
	} {
		id, number := uuid.NewString(), i+1
		if err := s.store.RestoreItem(ctx, model.ProjectItem{
			ID: id, Number: &number, Title: "work", Repo: item.repo, Archived: item.archived,
			CreatedAt: march1, UpdatedAt: march1,
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.store.AddItemToProject(ctx, model.Membership{ItemID: id, ProjectID: ids[item.project]}); err != nil {
			t.Fatal(err)
		}
	}
	itemCount := map[string]int{"alpha": 1, "done-old": 1, "dropped": 1, "Bravo": 1, "shelved": 2}

	zero, one, two := 0, 1, 2
	cases := []struct {
		name   string
		filter model.ProjectFilter
		want   []string
	}{
		{
			"every status, unclosed first by position and byte order, then newest close",
			model.ProjectFilter{Status: model.StatusAll},
			[]string{"shelved", "Bravo", "alpha", "later", "done-new", "done-old", "dropped"},
		},
		{"one status", model.ProjectFilter{Status: model.StatusActive}, []string{"Bravo", "alpha", "later"}},
		{"a closed status", model.ProjectFilter{Status: model.StatusCompleted}, []string{"done-new", "done-old"}},
		{"a repo counts archived items", model.ProjectFilter{Status: model.StatusAll, Repo: &webshop}, []string{"alpha", "done-old"}},
		{"an empty repo matches only items tagged empty", model.ProjectFilter{Status: model.StatusAll, Repo: &empty}, []string{"dropped"}},
		{"a repo and a status", model.ProjectFilter{Status: model.StatusActive, Repo: &webshop}, []string{"alpha"}},
		{"a limit keeps the first rows of the order", model.ProjectFilter{Status: model.StatusAll, Limit: &two}, []string{"shelved", "Bravo"}},
		{"a limit after a status", model.ProjectFilter{Status: model.StatusCompleted, Limit: &one}, []string{"done-new"}},
		{"a zero limit keeps nothing", model.ProjectFilter{Status: model.StatusAll, Limit: &zero}, []string{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			listed, err := s.ListProjects(c.filter)
			if err != nil {
				t.Fatal(err)
			}
			got := []string{}
			for _, project := range listed {
				got = append(got, names[project.ID])
				if project.ItemCount != itemCount[project.Name] {
					t.Errorf("%s counts %d items, want %d", project.Name, project.ItemCount, itemCount[project.Name])
				}
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("kept %v, want %v", got, c.want)
			}
		})
	}
}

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
		{"ids keep only the items they name", model.ItemFilter{Status: model.StatusAll, IDs: []string{ids["a"], ids["f"]}}, []string{"f", "a"}, []string{"a", "f"}},
		{"an empty id list keeps nothing", model.ItemFilter{Status: model.StatusAll, IDs: []string{}}, []string{}, []string{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			listed, err := s.ListItemDetails(c.filter)
			if err != nil {
				t.Fatal(err)
			}
			got := []string{}
			for _, item := range listed {
				got = append(got, names[item.ID])
			}
			if !slices.Equal(got, c.items) {
				t.Errorf("ListItemDetails kept %v, want %v", got, c.items)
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
		open := model.ItemFilter{Status: model.ItemStatusOpen}
		listed, err := s.ListItemDetails(open)
		if err != nil {
			t.Fatal(err)
		}
		held, err := s.ListProjectItems(project.ID, open)
		if err != nil {
			t.Fatal(err)
		}
		heldAsDetail := func(i model.ProjectItemInProject) model.ProjectItemDetail {
			return model.ProjectItemDetail{ProjectItem: i.ProjectItem, Projects: i.Projects, Memberships: i.Memberships, DependencyIDs: i.DependencyIDs, Tasks: i.Tasks}
		}
		for _, pair := range [][2]model.ProjectItemDetail{{listed[1], listed[0]}, {heldAsDetail(held[0]), heldAsDetail(held[1])}} {
			carriesWhatIsFiled(t, pair[0], pair[1], ids["b"])
		}
	})

	// The board's blocked filter reads each row's blocked, and projects items blocked
	// reads ListBlockedItems, so both show the same items only while these agree.
	t.Run("each row's blocked and blocker_ids agree with ListBlockedItems and GetBlockers", func(t *testing.T) {
		shelved, number := uuid.NewString(), 8
		names[shelved] = "h"
		if err := s.store.RestoreItem(ctx, model.ProjectItem{ID: shelved, Number: &number, Title: "work h", Archived: true, CreatedAt: created, UpdatedAt: created}); err != nil {
			t.Fatal(err)
		}
		for _, edge := range [][2]string{{ids["b"], shelved}, {ids["c"], ids["b"]}, {ids["e"], ids["d"]}} {
			if err := s.store.AddDependency(ctx, model.Dependency{ItemID: edge[0], DependsOnID: edge[1]}); err != nil {
				t.Fatal(err)
			}
		}
		listedBlocked, err := s.ListBlockedItems(nil)
		if err != nil {
			t.Fatal(err)
		}
		blocked := map[string]bool{}
		for _, item := range listedBlocked {
			blocked[item.ID] = true
		}
		if len(blocked) != 2 || !blocked[ids["a"]] || !blocked[ids["b"]] {
			t.Fatalf("ListBlockedItems listed %d items, want a and b", len(blocked))
		}
		agrees := func(read string, id string, servedBlocked bool, blockerIDs []string) {
			t.Helper()
			blockers, err := s.GetBlockers(id)
			if err != nil {
				t.Fatal(err)
			}
			want := []string{}
			for _, blocker := range blockers {
				want = append(want, blocker.ID)
			}
			if servedBlocked != blocked[id] || !slices.Equal(slices.Sorted(slices.Values(blockerIDs)), slices.Sorted(slices.Values(want))) {
				t.Errorf("%s served %s blocked=%v waiting on %v, want blocked=%v waiting on %v", read, names[id], servedBlocked, blockerIDs, blocked[id], want)
			}
		}
		for _, filter := range []model.ItemFilter{{Status: model.StatusAll}, {Status: model.ItemStatusOpen}} {
			listed, err := s.ListItemDetails(filter)
			if err != nil {
				t.Fatal(err)
			}
			for _, item := range listed {
				agrees("ListItemDetails "+filter.Status, item.ID, item.Blocked, item.BlockerIDs)
				alone, err := s.GetItem(item.ID)
				if err != nil {
					t.Fatal(err)
				}
				agrees("GetItem", item.ID, alone.Blocked, alone.BlockerIDs)
			}
			held, err := s.ListProjectItems(project.ID, filter)
			if err != nil {
				t.Fatal(err)
			}
			for _, item := range held {
				agrees("ListProjectItems "+filter.Status, item.ID, item.Blocked, item.BlockerIDs)
			}
		}
	})
}

func carriesWhatIsFiled(t *testing.T, a, b model.ProjectItemDetail, bID string) {
	t.Helper()
	var projectNames []string
	for _, p := range a.Projects {
		projectNames = append(projectNames, p.Name)
	}
	if !slices.Equal(projectNames, []string{"filtered", "elsewhere"}) || len(a.Memberships) != 2 {
		t.Errorf("a is filed in %v with %d memberships, want filtered and elsewhere", projectNames, len(a.Memberships))
	}
	if !slices.Equal(a.DependencyIDs, []string{bID}) || len(a.Tasks) != 1 || a.Tasks[0].Title != "step" {
		t.Errorf("a carries dependencies %v and tasks %v, want b and one step", a.DependencyIDs, a.Tasks)
	}
	if len(b.Projects) != 1 || len(b.DependencyIDs) != 0 || len(b.Tasks) != 0 {
		t.Errorf("b carries %d projects, %v dependencies and %d tasks, want one project and nothing else", len(b.Projects), b.DependencyIDs, len(b.Tasks))
	}
}
