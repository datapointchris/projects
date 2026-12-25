// Package store is the seam between the service's rules and a database. Every
// method takes and returns model types, so a store's generated code stays inside
// its own package.
package store

import (
	"context"
	"time"

	"github.com/datapointchris/projects/model"
)

// Store is a database the service can run its rules over.
type Store interface {
	Operations

	// InTx runs fn inside one transaction, so a mutation and its undo entry commit
	// together. Split apart, a failure between them leaves either an undo entry
	// for a change that never happened or a change nothing can reverse.
	//
	// A rule reads what it decides on through tx, so what fn read has to hold when
	// it commits. A store gives that with serializable isolation or by holding the
	// write lock from the start.
	//
	// An error from fn rolls back and returns unchanged, so a sentinel a rule
	// returned still matches. fn gets Operations rather than a Store, so a
	// transaction cannot nest.
	InTx(ctx context.Context, fn func(tx Operations) error) error
}

// Writer names who a transaction writes for. A store that keeps an audit trail
// records it beside each change, and one that keeps none ignores it. The service
// records Actor and Client on each undo entry, so an undo reverses only what its
// own client wrote.
type Writer struct {
	Actor string
	// Client is the client a write came through: a token's client id, or the
	// browser login's client for a session. One person's machines differ here
	// and share Actor.
	Client      string
	RequestID   string
	JobRunID    string
	Traceparent string
	Baggage     string
}

type writerKey struct{}

// WithWriter returns a context whose transactions write as writer.
func WithWriter(ctx context.Context, writer Writer) context.Context {
	return context.WithValue(ctx, writerKey{}, writer)
}

// WriterFrom answers the writer a context carries, or the zero Writer.
func WriterFrom(ctx context.Context) Writer {
	writer, _ := ctx.Value(writerKey{}).(Writer)
	return writer
}

// ItemQuery narrows a read of items by their own columns, so the store answers only
// the rows that its caller keeps. A nil field narrows nothing. The service decides
// what each item status means in these columns.
type ItemQuery struct {
	// IDs nil keeps every item, and any other list, an empty one included, only the
	// items it names.
	IDs       []string
	Archived  *bool
	Completed *bool
	// Repo nil keeps every item, an empty name the untagged ones, and any other
	// name the items tagged with it.
	Repo *string
	// CompletedFrom keeps the items completed at or after it, and CompletedBefore
	// the items completed before it. Either drops an item with no completion time.
	CompletedFrom   *time.Time
	CompletedBefore *time.Time
	Limit           *int
}

// KeepsEverything reports a query that narrows nothing.
func (q ItemQuery) KeepsEverything() bool {
	return q.IDs == nil && q.Archived == nil && q.Completed == nil && q.Repo == nil &&
		q.CompletedFrom == nil && q.CompletedBefore == nil && q.Limit == nil
}

// ProjectQuery narrows a read of projects, so the store answers only the rows that
// its caller keeps. A nil field narrows nothing.
type ProjectQuery struct {
	Status *string
	// Repo keeps the projects holding an item tagged with exactly this name,
	// archived items included. An empty name matches only items tagged with the
	// empty name, never the untagged ones.
	Repo  *string
	Limit *int
}

// Operations is every read and write the service's rules make. An id here is the
// row's own id, because resolving what a person typed is a rule.
//
// A read of one row answers model.ErrNotFound when the row is absent, and so does
// a write that returns the row it changed. A list answers a non-nil empty slice
// when nothing matches. A store that serves over a network wraps the driver's error
// in model.ErrUnavailable where the database cut a request off while shutting down,
// or refused a connection while starting up or shutting down.
type Operations interface {
	// ListProjects orders by position and then name.
	ListProjects(ctx context.Context) ([]model.Project, error)
	// ListProjectsWithIDs is ListProjects for the projects named, skipping an id
	// that names none.
	ListProjectsWithIDs(ctx context.Context, ids []string) ([]model.Project, error)
	// ListProjectsMatching answers the projects that query keeps, at most its Limit.
	// A project with no closing date comes first, then the most recently closed, as
	// model.CompareNewestCloseFirst orders them, and then by position, name and id.
	ListProjectsMatching(ctx context.Context, query ProjectQuery) ([]model.Project, error)
	// ListProjectItemFacts answers one row per membership, in no promised order.
	ListProjectItemFacts(ctx context.Context) ([]model.ProjectItemFact, error)
	// ListProjectItemFactsOfProjects is ListProjectItemFacts for the memberships of
	// the projects named.
	ListProjectItemFactsOfProjects(ctx context.Context, projectIDs []string) ([]model.ProjectItemFact, error)
	// ListProjectItemFactsForProject is ListProjectItemFacts for one project's memberships.
	ListProjectItemFactsForProject(ctx context.Context, projectID string) ([]model.ProjectItemFact, error)
	// ListProjectKinds orders by name, and so does ListProjectStatuses.
	ListProjectKinds(ctx context.Context) ([]string, error)
	ListProjectStatuses(ctx context.Context) ([]string, error)
	GetProject(ctx context.Context, id string) (model.Project, error)
	// CreateProject writes every field apart from CreatedAt. A name an active
	// project holds answers model.ErrDuplicateName, and an id already taken answers
	// model.ErrDuplicateID.
	CreateProject(ctx context.Context, project model.Project) (model.Project, error)
	// UpdateProject writes every field apart from CreatedAt, by ID. A name an active
	// project holds answers model.ErrDuplicateName.
	UpdateProject(ctx context.Context, project model.Project) (model.Project, error)
	UpdateProjectPosition(ctx context.Context, id string, position int) error
	// DeleteProject cascades to the project's memberships.
	DeleteProject(ctx context.Context, id string) error
	// RestoreProject inserts the whole row, or overwrites it apart from CreatedAt.
	// Restoring an active project into a name an active project holds answers
	// model.ErrDuplicateName.
	RestoreProject(ctx context.Context, project model.Project) error

	// ListItems answers the items that query keeps, newest first and then by id, at
	// most its Limit.
	ListItems(ctx context.Context, query ItemQuery) ([]model.ProjectItem, error)
	// ListItemsInProject answers the project's items that query keeps, ordered by
	// membership position, creation time and id, at most its Limit. ProjectCount
	// is how many projects hold each.
	ListItemsInProject(ctx context.Context, projectID string, query ItemQuery) ([]model.ProjectItemInProject, error)
	// ListBlockedItems is every open, unarchived item with an incomplete blocker
	// and the repo ItemQuery.Repo describes, newest first.
	ListBlockedItems(ctx context.Context, repo *string) ([]model.ProjectItem, error)
	// SearchItems matches a substring of the title or notes, ignoring ASCII case,
	// over archived items too, among the items with the repo ItemQuery.Repo
	// describes, newest first.
	SearchItems(ctx context.Context, words string, repo *string) ([]model.ProjectItem, error)
	GetItem(ctx context.Context, id string) (model.ProjectItem, error)
	GetItemByNumber(ctx context.Context, number int) (model.ProjectItem, error)
	// NextItemNumber allocates the number for an item about to be created in this
	// transaction. Only a service told it assigns numbers calls it.
	NextItemNumber(ctx context.Context) (int, error)
	// CreateItem writes ID, Number, Title, Notes and Repo. A nil Number stays
	// unset for whatever assigns it later. An id already taken answers
	// model.ErrDuplicateID.
	CreateItem(ctx context.Context, item model.ProjectItem) (model.ProjectItem, error)
	// UpdateItem writes Title, Notes, Repo, Completed, CompletedAt and Archived by
	// ID, and stamps UpdatedAt.
	UpdateItem(ctx context.Context, item model.ProjectItem) (model.ProjectItem, error)
	// DeleteItem cascades to the item's memberships, tasks, and dependencies in
	// both directions.
	DeleteItem(ctx context.Context, id string) error
	// RestoreItem inserts the whole row, or overwrites it apart from CreatedAt.
	RestoreItem(ctx context.Context, item model.ProjectItem) error

	// ListAllMemberships orders by project and then item.
	ListAllMemberships(ctx context.Context) ([]model.Membership, error)
	// ListMembershipsOfItems answers the memberships of the items named, ordered by
	// project and then item.
	ListMembershipsOfItems(ctx context.Context, itemIDs []string) ([]model.Membership, error)
	// ListItemMemberships orders by project.
	ListItemMemberships(ctx context.Context, itemID string) ([]model.Membership, error)
	// ListProjectMemberships orders by position and then item.
	ListProjectMemberships(ctx context.Context, projectID string) ([]model.Membership, error)
	GetMembership(ctx context.Context, itemID, projectID string) (model.Membership, error)
	// GetItemProjects orders by project position, creation time and id.
	GetItemProjects(ctx context.Context, itemID string) ([]model.Project, error)
	AddItemToProject(ctx context.Context, membership model.Membership) error
	RemoveItemFromProject(ctx context.Context, itemID, projectID string) error
	UpdateItemPosition(ctx context.Context, membership model.Membership) error
	// RestoreMembership inserts the row, and leaves an existing pairing alone. It
	// fails when the item or the project is gone.
	RestoreMembership(ctx context.Context, membership model.Membership) error

	// ListAllDependencies orders by item and then what it depends on.
	ListAllDependencies(ctx context.Context) ([]model.Dependency, error)
	// ListDependenciesOfItems answers the edges whose dependent is one of the items
	// named, ordered by item and then what it depends on.
	ListDependenciesOfItems(ctx context.Context, itemIDs []string) ([]model.Dependency, error)
	// ListDependenciesInvolvingItem covers both directions: the item as dependent
	// and the item as blocker.
	ListDependenciesInvolvingItem(ctx context.Context, itemID string) ([]model.Dependency, error)
	// ListDependencyItems answers what the item depends on, finished or not, by
	// number.
	ListDependencyItems(ctx context.Context, itemID string) ([]model.ProjectItem, error)
	AddDependency(ctx context.Context, edge model.Dependency) error
	RemoveDependency(ctx context.Context, edge model.Dependency) error
	// RestoreDependency inserts the edge, and leaves an existing one alone. It
	// fails when either item is gone.
	RestoreDependency(ctx context.Context, edge model.Dependency) error

	// ListAllTasks orders by item, position and then creation time.
	ListAllTasks(ctx context.Context) ([]model.ProjectItemTask, error)
	// ListTasksOfItems answers the tasks of the items named, in ListAllTasks's order.
	ListTasksOfItems(ctx context.Context, itemIDs []string) ([]model.ProjectItemTask, error)
	// ListTasksByItem orders by position and then creation time.
	ListTasksByItem(ctx context.Context, itemID string) ([]model.ProjectItemTask, error)
	GetTask(ctx context.Context, id string) (model.ProjectItemTask, error)
	// CreateTask writes ID, ItemID, Title and Position. An id already taken answers
	// model.ErrDuplicateID.
	CreateTask(ctx context.Context, task model.ProjectItemTask) (model.ProjectItemTask, error)
	// UpdateTask writes Title, Completed, CompletedAt and Position by ID.
	UpdateTask(ctx context.Context, task model.ProjectItemTask) (model.ProjectItemTask, error)
	DeleteTask(ctx context.Context, id string) error
	// RestoreTask inserts the whole row, or overwrites it apart from ItemID and
	// CreatedAt.
	RestoreTask(ctx context.Context, task model.ProjectItemTask) error

	// InsertUndoEntry writes Action, EntityType, EntityID, Actor, Client and
	// PreviousState. The store assigns ID, which rises with each entry, and
	// CreatedAt.
	InsertUndoEntry(ctx context.Context, entry model.UndoEntry) error
	// GetLatestUndoEntry answers the entry with the highest ID that actor wrote
	// through client.
	GetLatestUndoEntry(ctx context.Context, actor, client string) (model.UndoEntry, error)
	// ListUndoEntriesAfter answers every entry with an ID above id, lowest first,
	// whoever wrote it.
	ListUndoEntriesAfter(ctx context.Context, id int64) ([]model.UndoEntry, error)
	DeleteUndoEntry(ctx context.Context, id int64) error
	// CountUndoEntries counts the entries actor wrote through client.
	CountUndoEntries(ctx context.Context, actor, client string) (int, error)
}
