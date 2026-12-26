package service

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/datapointchris/projects/model"
	"github.com/datapointchris/projects/store"
)

// withItemCounts adds up each project's memberships.
func withItemCounts(projects []model.Project, facts []model.ProjectItemFact) []model.ProjectWithItemCount {
	counted := make(map[string]*model.ProjectWithItemCount, len(projects))
	repos := make(map[string]map[string]struct{}, len(projects))
	out := make([]model.ProjectWithItemCount, len(projects))
	for i, project := range projects {
		out[i] = model.ProjectWithItemCount{Project: project, Repos: []string{}}
		counted[project.ID] = &out[i]
		repos[project.ID] = map[string]struct{}{}
	}
	for _, fact := range facts {
		project, known := counted[fact.ProjectID]
		if !known {
			continue
		}
		project.ItemCount++
		if fact.Archived {
			continue
		}
		if fact.Completed {
			project.CompletedCount++
		} else {
			project.OpenCount++
		}
		if fact.Repo != nil {
			repos[fact.ProjectID][*fact.Repo] = struct{}{}
		}
	}
	for i := range out {
		for repo := range repos[out[i].ID] {
			out[i].Repos = append(out[i].Repos, repo)
		}
		slices.Sort(out[i].Repos)
	}
	return out
}

// ListProjects is the filtered read, narrowed and cut to its limit in the store's
// query. Closed projects come newest close first, and projects with no closing
// date ahead of them, by position. The item counts read only the kept projects'
// memberships.
func (s *Service) ListProjects(filter model.ProjectFilter) ([]model.ProjectWithItemCount, error) {
	ctx := s.ctx()
	query := store.ProjectQuery{Repo: filter.Repo, Limit: filter.Limit}
	if filter.Status != model.StatusAll {
		if err := refuseUnknownStatus(ctx, s.store, filter.Status); err != nil {
			return nil, err
		}
		query.Status = &filter.Status
	}
	projects, err := s.store.ListProjectsMatching(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("listing projects: %w", err)
	}
	if len(projects) == 0 {
		return []model.ProjectWithItemCount{}, nil
	}
	facts, err := s.itemFactsOfKeptProjects(ctx, query, projects)
	if err != nil {
		return nil, fmt.Errorf("listing item counts: %w", err)
	}
	return withItemCounts(projects, facts), nil
}

// itemFactsOfKeptProjects reads the memberships of the projects a query kept. A
// query that narrows nothing keeps every project, and reading the memberships
// whole is then faster than looking each project's up by id.
func (s *Service) itemFactsOfKeptProjects(ctx context.Context, query store.ProjectQuery, kept []model.Project) ([]model.ProjectItemFact, error) {
	if query == (store.ProjectQuery{}) {
		return s.store.ListProjectItemFacts(ctx)
	}
	projectIDs := make([]string, len(kept))
	for i, project := range kept {
		projectIDs[i] = project.ID
	}
	return s.store.ListProjectItemFactsOfProjects(ctx, projectIDs)
}

// refuseBadItemFilter names what is wrong with a filter rather than answering it
// with an empty list.
func refuseBadItemFilter(filter model.ItemFilter) error {
	if filter.Since != nil && filter.Until != nil && filter.Since.After(*filter.Until) {
		return refuse(model.ErrInvertedWindow, "since %s is later than until %s",
			isoInstant(*filter.Since), isoInstant(*filter.Until))
	}
	switch filter.Status {
	case model.ItemStatusOpen, model.ItemStatusCompleted, model.ItemStatusArchived, model.StatusAll:
		return nil
	}
	return refuse(model.ErrUnknownItemStatus, "Unknown item status %s. Known statuses: open, completed, archived, all",
		quoteName(filter.Status))
}

func isoInstant(t time.Time) string {
	if t.Nanosecond() == 0 {
		return t.Format("2006-01-02T15:04:05-07:00")
	}
	return t.Format("2006-01-02T15:04:05.000000-07:00")
}

// itemQueryOf asks the store for the items a filter keeps. An item's status is
// archived when it is archived, whatever its completion, so only open and
// completed name both columns. A nil repo is no filter, and an empty one asks for
// the untagged items, which are a different question from any repo.
func itemQueryOf(filter model.ItemFilter) store.ItemQuery {
	no, yes := false, true
	query := store.ItemQuery{
		IDs:             filter.IDs,
		Repo:            filter.Repo,
		CompletedFrom:   filter.Since,
		CompletedBefore: filter.Until,
		Limit:           filter.Limit,
	}
	switch filter.Status {
	case model.ItemStatusOpen:
		query.Archived, query.Completed = &no, &no
	case model.ItemStatusCompleted:
		query.Archived, query.Completed = &no, &yes
	case model.ItemStatusArchived:
		query.Archived = &yes
	}
	return query
}

// ListItemDetails answers the items a filter keeps, newest first, each carrying what
// is filed against it.
func (s *Service) ListItemDetails(filter model.ItemFilter) ([]model.ProjectItemDetail, error) {
	if err := refuseBadItemFilter(filter); err != nil {
		return nil, err
	}
	ctx := s.ctx()
	query := itemQueryOf(filter)
	items, err := s.store.ListItems(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("listing items: %w", err)
	}
	if query.KeepsEverything() {
		return s.withTheWholeStoreFiled(ctx, items)
	}
	return s.withEverythingFiled(ctx, items)
}

// ListProjectItems scopes a filter to one project, in project order, each item
// carrying what is filed against it. A scope selects which rows come back and not
// which states, so the filter means what it means in ListItemDetails.
func (s *Service) ListProjectItems(projectRef string, filter model.ItemFilter) ([]model.ProjectItemInProject, error) {
	ctx := s.ctx()
	project, err := resolveProject(ctx, s.store, projectRef)
	if err != nil {
		return nil, err
	}
	if err := refuseBadItemFilter(filter); err != nil {
		return nil, err
	}
	return s.filedItemsInProject(ctx, project.ID, itemQueryOf(filter))
}

// ListItemsByProject is ListProjectItems without the archived items. No item status
// names open and completed together, so the store is asked for the archived column.
func (s *Service) ListItemsByProject(projectRef string) ([]model.ProjectItemInProject, error) {
	ctx := s.ctx()
	project, err := resolveProject(ctx, s.store, projectRef)
	if err != nil {
		return nil, err
	}
	unarchived := false
	return s.filedItemsInProject(ctx, project.ID, store.ItemQuery{Archived: &unarchived})
}

func (s *Service) filedItemsInProject(ctx context.Context, projectID string, query store.ItemQuery) ([]model.ProjectItemInProject, error) {
	items, err := s.store.ListItemsInProject(ctx, projectID, query)
	if err != nil {
		return nil, fmt.Errorf("listing items in project: %w", err)
	}
	return s.withEverythingFiledInProject(ctx, items)
}

// ListBlockedItems is every item isBlocked keeps, narrowed to a repo, each item
// carrying what is filed against it. Each store states the rule in SQL, so the read
// costs the blocked rows rather than the store.
func (s *Service) ListBlockedItems(repo *string) ([]model.ProjectItemDetail, error) {
	ctx := s.ctx()
	items, err := s.store.ListBlockedItems(ctx, repo)
	if err != nil {
		return nil, fmt.Errorf("listing blocked: %w", err)
	}
	return s.withEverythingFiled(ctx, items)
}

// SearchItems matches archived items too, narrowed to a repo, each carrying what
// is filed against it.
func (s *Service) SearchItems(query string, repo *string) ([]model.ProjectItemDetail, error) {
	ctx := s.ctx()
	items, err := s.store.SearchItems(ctx, query, repo)
	if err != nil {
		return nil, fmt.Errorf("searching items: %w", err)
	}
	return s.withEverythingFiled(ctx, items)
}

// ListBlockerItems is GetBlockers with each blocker carrying what is filed against it.
func (s *Service) ListBlockerItems(itemRef string) ([]model.ProjectItemDetail, error) {
	blockers, err := s.GetBlockers(itemRef)
	if err != nil {
		return nil, err
	}
	return s.withEverythingFiled(s.ctx(), blockers)
}

// filedRows is what is filed against a list's items: their memberships, the
// projects those name, their dependency edges and their tasks. dependedOn is each
// item those edges reach that the list does not hold, which says whether it blocks.
type filedRows struct {
	projects     []model.Project
	memberships  []model.Membership
	dependencies []model.Dependency
	tasks        []model.ProjectItemTask
	dependedOn   []model.ProjectItem
}

// withTheWholeStoreFiled is withEverythingFiled for a list that kept every item.
// Every row in the four tables is then filed against a kept item, and reading the
// tables whole is faster than looking each item's rows up by id.
func (s *Service) withTheWholeStoreFiled(ctx context.Context, items []model.ProjectItem) ([]model.ProjectItemDetail, error) {
	if len(items) == 0 {
		return []model.ProjectItemDetail{}, nil
	}
	var rows filedRows
	var err error
	if rows.projects, err = s.store.ListProjects(ctx); err != nil {
		return nil, fmt.Errorf("listing projects: %w", err)
	}
	if rows.memberships, err = s.store.ListAllMemberships(ctx); err != nil {
		return nil, fmt.Errorf("listing memberships: %w", err)
	}
	if rows.dependencies, err = s.store.ListAllDependencies(ctx); err != nil {
		return nil, fmt.Errorf("listing dependencies: %w", err)
	}
	if rows.tasks, err = s.store.ListAllTasks(ctx); err != nil {
		return nil, fmt.Errorf("listing tasks: %w", err)
	}
	return filedAgainst(items, rows), nil
}

// withEverythingFiled joins each item to its projects, memberships, dependencies
// and tasks over four reads scoped to these items, so a list costs what it
// answers rather than the size of the store.
func (s *Service) withEverythingFiled(ctx context.Context, items []model.ProjectItem) ([]model.ProjectItemDetail, error) {
	if len(items) == 0 {
		return []model.ProjectItemDetail{}, nil
	}
	itemIDs := make([]string, len(items))
	for i, item := range items {
		itemIDs[i] = item.ID
	}
	memberships, err := s.store.ListMembershipsOfItems(ctx, itemIDs)
	if err != nil {
		return nil, fmt.Errorf("listing memberships: %w", err)
	}
	dependencies, err := s.store.ListDependenciesOfItems(ctx, itemIDs)
	if err != nil {
		return nil, fmt.Errorf("listing dependencies: %w", err)
	}
	tasks, err := s.store.ListTasksOfItems(ctx, itemIDs)
	if err != nil {
		return nil, fmt.Errorf("listing tasks: %w", err)
	}
	dependedOn, err := s.dependedOnOutside(ctx, items, dependencies)
	if err != nil {
		return nil, err
	}
	projectIDs := make([]string, 0, len(memberships))
	for _, membership := range memberships {
		projectIDs = append(projectIDs, membership.ProjectID)
	}
	slices.Sort(projectIDs)
	projects, err := s.store.ListProjectsWithIDs(ctx, slices.Compact(projectIDs))
	if err != nil {
		return nil, fmt.Errorf("listing projects: %w", err)
	}
	return filedAgainst(items, filedRows{projects: projects, memberships: memberships, dependencies: dependencies, tasks: tasks, dependedOn: dependedOn}), nil
}

// dependedOnOutside reads, in one read by id, each item the dependencies reach that
// items does not hold.
func (s *Service) dependedOnOutside(ctx context.Context, items []model.ProjectItem, dependencies []model.Dependency) ([]model.ProjectItem, error) {
	held := make(map[string]bool, len(items))
	for _, item := range items {
		held[item.ID] = true
	}
	var outside []string
	for _, dependency := range dependencies {
		if !held[dependency.DependsOnID] {
			outside = append(outside, dependency.DependsOnID)
		}
	}
	if len(outside) == 0 {
		return nil, nil
	}
	slices.Sort(outside)
	dependedOn, err := s.store.ListItems(ctx, store.ItemQuery{IDs: slices.Compact(outside)})
	if err != nil {
		return nil, fmt.Errorf("listing depended-on items: %w", err)
	}
	return dependedOn, nil
}

// withEverythingFiledInProject is withEverythingFiled for items as one project holds
// them.
func (s *Service) withEverythingFiledInProject(ctx context.Context, items []model.ProjectItemInProject) ([]model.ProjectItemInProject, error) {
	plain := make([]model.ProjectItem, len(items))
	for i, item := range items {
		plain[i] = item.ProjectItem
	}
	filed, err := s.withEverythingFiled(ctx, plain)
	if err != nil {
		return nil, err
	}
	for i, detail := range filed {
		items[i].Projects, items[i].Memberships = detail.Projects, detail.Memberships
		items[i].DependencyIDs, items[i].Tasks = detail.DependencyIDs, detail.Tasks
		items[i].BlockerIDs, items[i].Blocked = detail.BlockerIDs, detail.Blocked
	}
	return items, nil
}

func filedAgainst(items []model.ProjectItem, rows filedRows) []model.ProjectItemDetail {
	projectByID := make(map[string]model.Project, len(rows.projects))
	for _, project := range rows.projects {
		projectByID[project.ID] = project
	}
	membershipsOf := make(map[string][]model.Membership)
	for _, membership := range rows.memberships {
		membershipsOf[membership.ItemID] = append(membershipsOf[membership.ItemID], membership)
	}
	dependenciesOf := make(map[string][]string)
	for _, dependency := range rows.dependencies {
		dependenciesOf[dependency.ItemID] = append(dependenciesOf[dependency.ItemID], dependency.DependsOnID)
	}
	tasksOf := make(map[string][]model.ProjectItemTask)
	for _, task := range rows.tasks {
		tasksOf[task.ItemID] = append(tasksOf[task.ItemID], task)
	}
	itemByID := make(map[string]model.ProjectItem, len(items)+len(rows.dependedOn))
	for _, item := range slices.Concat(items, rows.dependedOn) {
		itemByID[item.ID] = item
	}

	out := make([]model.ProjectItemDetail, len(items))
	for i, item := range items {
		filed := model.ProjectItemDetail{
			ProjectItem:   item,
			Projects:      []model.Project{},
			Memberships:   orEmpty(membershipsOf[item.ID]),
			DependencyIDs: orEmpty(dependenciesOf[item.ID]),
			BlockerIDs:    []string{},
			Tasks:         orEmpty(tasksOf[item.ID]),
		}
		for _, id := range filed.DependencyIDs {
			if dependency, ok := itemByID[id]; ok && blocks(dependency) {
				filed.BlockerIDs = append(filed.BlockerIDs, id)
			}
		}
		filed.Blocked = isBlocked(item, filed.BlockerIDs)
		for _, membership := range filed.Memberships {
			filed.Projects = append(filed.Projects, projectByID[membership.ProjectID])
		}
		sortProjectsByPosition(filed.Projects)
		out[i] = filed
	}
	return out
}

func orEmpty[T any](rows []T) []T {
	if rows == nil {
		return []T{}
	}
	return rows
}

func sortProjectsByPosition(projects []model.Project) {
	slices.SortStableFunc(projects, func(a, b model.Project) int {
		return cmp.Or(
			cmp.Compare(a.Position, b.Position),
			a.CreatedAt.Compare(b.CreatedAt),
			strings.Compare(a.ID, b.ID),
		)
	})
}

// refuseUnknownKind reads the lookup table, whose foreign key would refuse the row
// anyway, so a client reads which kinds this store holds.
func refuseUnknownKind(ctx context.Context, reader store.Operations, kind string) error {
	known, err := reader.ListProjectKinds(ctx)
	if err != nil {
		return fmt.Errorf("listing project kinds: %w", err)
	}
	if slices.Contains(known, kind) {
		return nil
	}
	return refuse(model.ErrUnknownKind, "Unknown project kind %s. Known kinds: %s", quoteName(kind), strings.Join(known, ", "))
}

func refuseUnknownStatus(ctx context.Context, reader store.Operations, status string) error {
	known, err := reader.ListProjectStatuses(ctx)
	if err != nil {
		return fmt.Errorf("listing project statuses: %w", err)
	}
	if slices.Contains(known, status) {
		return nil
	}
	return refuse(model.ErrUnknownStatus, "Unknown project status %s. Known statuses: %s, all", quoteName(status), strings.Join(known, ", "))
}
