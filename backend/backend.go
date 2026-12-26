package backend

import "github.com/datapointchris/projects/model"

// Backend defines the interface for all data operations. service.Service holds
// the rules over a store, and apiclient.Backend reaches them through the API.
type Backend interface {
	// Projects
	// ListProjectsByStatus takes a status name or model.StatusAll.
	ListProjectsByStatus(status string) ([]model.ProjectWithItemCount, error)
	GetProject(id string) (*model.ProjectWithItemCount, error)
	CreateProject(input model.CreateProject) (*model.Project, error)
	UpdateProject(id string, input model.UpdateProject) (*model.Project, error)
	// SetProjectStatus moves a project between active, someday, completed and
	// dropped. The closing timestamp and the reason are derived from the
	// transition rather than sent, so they cannot contradict the status they
	// describe.
	SetProjectStatus(id, status string, reason *string) (*model.Project, error)
	DeleteProject(id string) error
	ReorderProject(projectID string, newPosition int) error

	// Items
	// ListItemDetails is every item the filter keeps, newest first, each carrying its
	// projects, memberships, dependency edges and tasks. A view over the whole store
	// reads it once with StatusAll, and derives every table from the answer.
	ListItemDetails(filter model.ItemFilter) ([]model.ProjectItemDetail, error)
	// ListItemsByProject is one project's unarchived items in project order, each
	// carrying what ListItemDetails carries.
	ListItemsByProject(projectID string) ([]model.ProjectItemInProject, error)
	GetItem(id string) (*model.ProjectItemDetail, error)
	CreateItem(input model.CreateProjectItem) (*model.ProjectItemDetail, error)
	UpdateItem(id string, input model.UpdateProjectItem) (*model.ProjectItem, error)
	DeleteItem(id string) error
	ReorderItem(itemID, projectID string, newPosition int) error

	// Multi-project membership
	AddToProject(itemID, projectID string) error
	RemoveFromProject(itemID, projectID string) error
	GetItemProjects(itemID string) ([]model.Project, error)

	// Dependencies
	AddDependency(itemID, dependsOn string) error
	RemoveDependency(itemID, dependsOn string) error
	// GetBlockers answers for one item and returns only the incomplete ones, so a
	// whole graph is built from ListItemDetails instead, which keeps the finished
	// nodes that hold a chain together once part of it is done.
	GetBlockers(itemID string) ([]model.ProjectItem, error)

	// Tasks
	ListTasks(itemID string) ([]model.ProjectItemTask, error)
	CreateTask(itemID string, input model.CreateProjectItemTask) (*model.ProjectItemTask, error)
	UpdateTask(itemID, taskID string, input model.UpdateProjectItemTask) (*model.ProjectItemTask, error)
	DeleteTask(itemID, taskID string) error

	// Filters
	ListArchived(projectID string) ([]model.ProjectItemInProject, error)

	// Undo
	Undo() (*model.UndoResult, error)
	CanUndo() (bool, error)
}
