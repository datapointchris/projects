-- name: ListProjectKinds :many
SELECT name FROM project_kinds ORDER BY name;

-- name: ListProjectStatuses :many
SELECT name FROM project_statuses ORDER BY name;

-- The narrowing is store.ProjectQuery's: a null argument narrows nothing. A repo
-- matches an item tagged with exactly that name, archived items included.
-- closed_at is text in more than one format, so the order reads the instant that
-- julianday takes from it, and puts the projects with no closing date first.
-- name: ListProjectsMatching :many
SELECT p.* FROM projects p
WHERE (CAST(sqlc.narg(status) AS TEXT) IS NULL OR p.status = sqlc.narg(status))
  AND (CAST(sqlc.narg(repo) AS TEXT) IS NULL
       OR EXISTS (SELECT 1 FROM project_item_memberships m
                  INNER JOIN project_items pi ON m.item_id = pi.id
                  WHERE m.project_id = p.id AND pi.repo = sqlc.narg(repo)))
ORDER BY p.closed_at IS NOT NULL ASC, julianday(p.closed_at) DESC, p.position ASC, p.name ASC, p.id ASC
LIMIT CAST(coalesce(sqlc.narg(row_limit), -1) AS INTEGER);

-- One row per membership, which the rule adding them up reads whole.
-- name: ListProjectItemFacts :many
SELECT m.project_id, pi.completed, pi.archived, pi.repo
FROM project_item_memberships m
INNER JOIN project_items pi ON m.item_id = pi.id;

-- The ids bind as one JSON array, as the other id-scoped reads below do.
-- name: ListProjectItemFactsOfProjects :many
WITH wanted AS (SELECT CAST(sqlc.arg(project_ids) AS TEXT) AS ids)
SELECT m.project_id, pi.completed, pi.archived, pi.repo
FROM wanted, json_each(wanted.ids) j, project_item_memberships m, project_items pi
WHERE m.project_id = j.value AND pi.id = m.item_id;

-- name: ListProjectItemFactsForProject :many
SELECT m.project_id, pi.completed, pi.archived, pi.repo
FROM project_item_memberships m
INNER JOIN project_items pi ON m.item_id = pi.id
WHERE m.project_id = ?;

-- name: GetProject :one
SELECT * FROM projects WHERE id = ?;

-- name: CreateProject :one
INSERT INTO projects (id, name, description, kind, status, status_reason, closed_at, position)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: UpdateProject :one
UPDATE projects
SET name = ?,
    description = ?,
    kind = ?,
    status = ?,
    status_reason = ?,
    closed_at = ?,
    position = ?
WHERE id = ?
RETURNING *;

-- name: DeleteProject :exec
DELETE FROM projects WHERE id = ?;

-- name: UpdateProjectPosition :exec
UPDATE projects SET position = ? WHERE id = ?;

-- The narrowing in ListItems and ListItemsInProject is store.ItemQuery's: a null
-- argument narrows nothing. An empty repo asks for the untagged items. The ids are a
-- JSON array, bound through a CTE because sqlc leaves an argument inside json_each(...)
-- unbound, and an empty array keeps no item. Each subquery reads the CTE itself rather
-- than a column of the outer row, so SQLite builds the id list once instead of parsing
-- the JSON again for every item. completed_at is text in more than one format, so the
-- window compares the instants julianday reads from it rather than the text.
-- name: ListItems :many
WITH wanted AS (SELECT CAST(sqlc.narg(ids) AS TEXT) AS ids)
SELECT pi.* FROM project_items pi
WHERE ((SELECT w.ids FROM wanted w) IS NULL
       OR pi.id IN (SELECT j.value FROM wanted w, json_each(w.ids) j))
  AND (CAST(sqlc.narg(archived) AS INTEGER) IS NULL OR pi.archived = sqlc.narg(archived))
  AND (CAST(sqlc.narg(completed) AS INTEGER) IS NULL OR pi.completed = sqlc.narg(completed))
  AND (CAST(sqlc.narg(repo) AS TEXT) IS NULL
       OR (sqlc.narg(repo) = '' AND pi.repo IS NULL)
       OR (sqlc.narg(repo) <> '' AND pi.repo = sqlc.narg(repo)))
  AND (CAST(sqlc.narg(completed_from) AS TEXT) IS NULL
       OR julianday(pi.completed_at) >= julianday(sqlc.narg(completed_from)))
  AND (CAST(sqlc.narg(completed_before) AS TEXT) IS NULL
       OR julianday(pi.completed_at) < julianday(sqlc.narg(completed_before)))
ORDER BY pi.created_at DESC, pi.id ASC
LIMIT CAST(coalesce(sqlc.narg(row_limit), -1) AS INTEGER);

-- name: ListItemsInProject :many
WITH wanted AS (SELECT CAST(sqlc.narg(ids) AS TEXT) AS ids)
SELECT pi.*, m.position AS membership_position,
    (SELECT COUNT(*) FROM project_item_memberships m2 WHERE m2.item_id = pi.id) AS project_count
FROM project_items pi
INNER JOIN project_item_memberships m ON pi.id = m.item_id
WHERE m.project_id = sqlc.arg(project_id)
  AND ((SELECT w.ids FROM wanted w) IS NULL
       OR pi.id IN (SELECT j.value FROM wanted w, json_each(w.ids) j))
  AND (CAST(sqlc.narg(archived) AS INTEGER) IS NULL OR pi.archived = sqlc.narg(archived))
  AND (CAST(sqlc.narg(completed) AS INTEGER) IS NULL OR pi.completed = sqlc.narg(completed))
  AND (CAST(sqlc.narg(repo) AS TEXT) IS NULL
       OR (sqlc.narg(repo) = '' AND pi.repo IS NULL)
       OR (sqlc.narg(repo) <> '' AND pi.repo = sqlc.narg(repo)))
  AND (CAST(sqlc.narg(completed_from) AS TEXT) IS NULL
       OR julianday(pi.completed_at) >= julianday(sqlc.narg(completed_from)))
  AND (CAST(sqlc.narg(completed_before) AS TEXT) IS NULL
       OR julianday(pi.completed_at) < julianday(sqlc.narg(completed_before)))
ORDER BY m.position, pi.created_at, pi.id
LIMIT CAST(coalesce(sqlc.narg(row_limit), -1) AS INTEGER);

-- name: GetItem :one
SELECT * FROM project_items WHERE id = ?;

-- name: GetItemByNumber :one
SELECT * FROM project_items WHERE number = ?;

-- name: CreateItem :one
INSERT INTO project_items (id, number, title, notes, repo)
VALUES (?, ?, ?, ?, ?)
RETURNING *;

-- name: NextItemNumber :one
SELECT COALESCE(MAX(number), 0) + 1 FROM project_items;

-- name: UpdateItem :one
UPDATE project_items
SET title = ?,
    notes = ?,
    repo = ?,
    completed = ?,
    completed_at = ?,
    archived = ?,
    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
WHERE id = ?
RETURNING *;

-- name: DeleteItem :exec
DELETE FROM project_items WHERE id = ?;

-- name: AddItemToProject :exec
INSERT INTO project_item_memberships (item_id, project_id, position)
VALUES (?, ?, ?);

-- name: RemoveItemFromProject :exec
DELETE FROM project_item_memberships WHERE item_id = ? AND project_id = ?;

-- name: GetItemProjects :many
SELECT p.*
FROM projects p
INNER JOIN project_item_memberships m ON p.id = m.project_id
WHERE m.item_id = ?
ORDER BY p.position, p.created_at, p.id;

-- name: UpdateItemPosition :exec
UPDATE project_item_memberships SET position = ? WHERE item_id = ? AND project_id = ?;

-- Undo of a delete puts back rows that may already be there, and OR IGNORE leaves
-- those alone. It does not cover a foreign key: a counterpart gone since fails
-- the insert.
-- name: RestoreMembership :exec
INSERT OR IGNORE INTO project_item_memberships (item_id, project_id, position)
VALUES (?, ?, ?);

-- name: GetMembership :one
SELECT * FROM project_item_memberships WHERE item_id = ? AND project_id = ?;

-- name: GetItemMemberships :many
SELECT * FROM project_item_memberships WHERE item_id = ? ORDER BY project_id;

-- name: GetProjectMemberships :many
SELECT * FROM project_item_memberships WHERE project_id = ? ORDER BY position, item_id;

-- name: AddDependency :exec
INSERT INTO project_item_dependencies (item_id, depends_on_id) VALUES (?, ?);

-- name: RemoveDependency :exec
DELETE FROM project_item_dependencies WHERE item_id = ? AND depends_on_id = ?;

-- name: ListDependencyItems :many
SELECT pi.*
FROM project_items pi
INNER JOIN project_item_dependencies d ON pi.id = d.depends_on_id
WHERE d.item_id = ?
ORDER BY pi.number, pi.id;

-- name: GetAllDependencies :many
SELECT * FROM project_item_dependencies ORDER BY item_id, depends_on_id;

-- Both directions: deleting an item drops the rows where it is the dependent
-- and the rows where it is the blocker.
-- name: GetDependenciesInvolvingItem :many
SELECT * FROM project_item_dependencies
WHERE item_id = ? OR depends_on_id = ?
ORDER BY item_id, depends_on_id;

-- name: SearchItems :many
SELECT * FROM project_items
WHERE (title LIKE '%' || CAST(sqlc.arg(words) AS TEXT) || '%' OR notes LIKE '%' || sqlc.arg(words) || '%')
  AND (CAST(sqlc.narg(repo) AS TEXT) IS NULL
       OR (sqlc.narg(repo) = '' AND repo IS NULL)
       OR (sqlc.narg(repo) <> '' AND repo = sqlc.narg(repo)))
ORDER BY created_at DESC, id ASC;

-- name: ListBlockedItems :many
SELECT DISTINCT pi.*
FROM project_items pi
INNER JOIN project_item_dependencies d ON pi.id = d.item_id
INNER JOIN project_items blocker ON d.depends_on_id = blocker.id
WHERE blocker.completed = 0
  AND pi.completed = 0
  AND pi.archived = 0
  AND (CAST(sqlc.narg(repo) AS TEXT) IS NULL
       OR (sqlc.narg(repo) = '' AND pi.repo IS NULL)
       OR (sqlc.narg(repo) <> '' AND pi.repo = sqlc.narg(repo)))
ORDER BY pi.created_at DESC, pi.id ASC;

-- name: ListTasksByItem :many
SELECT * FROM project_item_tasks
WHERE item_id = ?
ORDER BY position, created_at;

-- name: GetTask :one
SELECT * FROM project_item_tasks WHERE id = ?;

-- name: CreateTask :one
INSERT INTO project_item_tasks (id, item_id, title, position)
VALUES (?, ?, ?, ?)
RETURNING *;

-- name: UpdateTask :one
UPDATE project_item_tasks
SET title = ?,
    completed = ?,
    completed_at = ?,
    position = ?
WHERE id = ?
RETURNING *;

-- name: DeleteTask :exec
DELETE FROM project_item_tasks WHERE id = ?;

-- Undo: a restore inserts the whole row, or, where it is still there, rewrites what an edit can change.

-- name: RestoreProject :exec
INSERT INTO projects (id, name, description, kind, status, status_reason, closed_at, position, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
    name = excluded.name,
    description = excluded.description,
    kind = excluded.kind,
    status = excluded.status,
    status_reason = excluded.status_reason,
    closed_at = excluded.closed_at,
    position = excluded.position;

-- name: RestoreItem :exec
INSERT INTO project_items (id, number, title, notes, repo, completed, completed_at, archived, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
    number = excluded.number,
    title = excluded.title,
    notes = excluded.notes,
    repo = excluded.repo,
    completed = excluded.completed,
    completed_at = excluded.completed_at,
    archived = excluded.archived,
    updated_at = excluded.updated_at;

-- name: RestoreTask :exec
INSERT INTO project_item_tasks (id, item_id, title, completed, completed_at, position, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
    title = excluded.title,
    completed = excluded.completed,
    completed_at = excluded.completed_at,
    position = excluded.position;

-- name: UpsertDependency :exec
INSERT OR IGNORE INTO project_item_dependencies (item_id, depends_on_id)
VALUES (?, ?);

-- name: ListAllProjectsRaw :many
SELECT * FROM projects ORDER BY position, name;

-- name: ListAllMemberships :many
SELECT * FROM project_item_memberships ORDER BY project_id, item_id;

-- name: ListAllTasks :many
SELECT * FROM project_item_tasks ORDER BY item_id, position, created_at;

-- The reads scoped to a list of ids take it as one JSON array, which binds one
-- argument however long the list. sqlc leaves an argument inside json_each(...)
-- unbound, so each names it in a CTE first.
-- name: ListProjectsWithIDs :many
WITH wanted AS (SELECT CAST(sqlc.arg(ids) AS TEXT) AS ids)
SELECT p.* FROM projects p, wanted, json_each(wanted.ids) j
WHERE p.id = j.value
ORDER BY p.position, p.name;

-- name: ListMembershipsOfItems :many
WITH wanted AS (SELECT CAST(sqlc.arg(item_ids) AS TEXT) AS ids)
SELECT m.* FROM project_item_memberships m, wanted, json_each(wanted.ids) j
WHERE m.item_id = j.value
ORDER BY m.project_id, m.item_id;

-- name: ListDependenciesOfItems :many
WITH wanted AS (SELECT CAST(sqlc.arg(item_ids) AS TEXT) AS ids)
SELECT d.* FROM project_item_dependencies d, wanted, json_each(wanted.ids) j
WHERE d.item_id = j.value
ORDER BY d.item_id, d.depends_on_id;

-- name: ListTasksOfItems :many
WITH wanted AS (SELECT CAST(sqlc.arg(item_ids) AS TEXT) AS ids)
SELECT t.* FROM project_item_tasks t, wanted, json_each(wanted.ids) j
WHERE t.item_id = j.value
ORDER BY t.item_id, t.position, t.created_at;

-- Undo

-- name: InsertUndoLog :exec
INSERT INTO undo_log (action, entity_type, entity_id, actor, client, previous_state)
VALUES (?, ?, ?, ?, ?, ?);

-- name: GetLatestUndoLog :one
SELECT * FROM undo_log WHERE actor = ? AND client = ? ORDER BY id DESC LIMIT 1;

-- name: ListUndoLogsAfter :many
SELECT * FROM undo_log WHERE id > ? ORDER BY id;

-- name: DeleteUndoLog :exec
DELETE FROM undo_log WHERE id = ?;

-- name: CountUndoLogs :one
SELECT COUNT(*) FROM undo_log WHERE actor = ? AND client = ?;
