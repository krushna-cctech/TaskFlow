package service

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/krushna-cctech/TaskFlow/model"
)

// positionStep is the gap between task positions in a column: 1024, 2048, ...
// A new task goes 1024 below the last one; a move renumbers its column.
const positionStep = 1024

// ListTasks returns one page of a board's tasks, filtered and sorted for
// the board view, the archive view or the trash view (US-11, US-13, US-15).
func (s *service) ListTasks(_ context.Context, boardID int64, f model.TaskFilter) (model.TaskPage, error) {
	s.mtx.RLock()
	defer s.mtx.RUnlock()

	columns, err := s.boards.Columns(boardID)
	if err != nil {
		return model.TaskPage{}, err
	}
	offset, err := checkFilter(f, columns)
	if err != nil {
		return model.TaskPage{}, err
	}
	all, err := s.tasks.GetMany(boardID)
	if err != nil {
		return model.TaskPage{}, err
	}

	// Keep only the tasks that match every filter.
	today := s.today()
	query := strings.ToLower(strings.TrimSpace(f.Query))
	matched := []model.Task{}
	for _, t := range all {
		t.IsOverdue = isOverdue(t, columns, today)
		if matches(t, f, query) {
			matched = append(matched, t)
		}
	}
	sortTasks(matched, f.State, columns)

	// Cut out the requested page. The next cursor is where the next page starts.
	page := model.TaskPage{Items: []model.Task{}}
	if offset < len(matched) {
		end := offset + f.Limit
		if end < len(matched) {
			next := strconv.Itoa(end)
			page.NextCursor = &next
		} else {
			end = len(matched)
		}
		page.Items = matched[offset:end]
	}
	return page, nil
}

// CreateTask adds a task at the bottom of the chosen column (US-04).
func (s *service) CreateTask(_ context.Context, task model.Task) (model.Task, error) {
	s.mtx.Lock()
	defer s.mtx.Unlock()

	columns, err := s.boards.Columns(task.BoardID)
	if err != nil {
		return model.Task{}, err
	}

	// Check every field first, so the client sees all problems at once.
	var v ValidationError
	task.Title = checkTitle(&v, task.Title)
	checkDescription(&v, task.Description)
	checkPriority(&v, task.Priority)
	if findColumn(columns, task.ColumnID) == nil {
		v.Add("column_id", "Column does not belong to this board.")
	}
	if err := v.Err(); err != nil {
		return model.Task{}, err
	}

	position, err := s.bottomPosition(task.BoardID, task.ColumnID)
	if err != nil {
		return model.Task{}, err
	}

	now := s.timestamp()
	task.Position = position
	task.State = model.StateActive
	task.Version = 1
	task.CreatedAt = now
	task.UpdatedAt = now

	created, err := s.tasks.Create(task)
	if err != nil {
		return model.Task{}, err
	}
	if err := s.touchBoard(task.BoardID, now); err != nil {
		return model.Task{}, err
	}
	return s.withOverdue(created)
}

// GetTask returns one task with all its details (US-05).
func (s *service) GetTask(_ context.Context, id int64) (model.Task, error) {
	s.mtx.RLock()
	defer s.mtx.RUnlock()

	task, err := s.tasks.GetOne(id)
	if err != nil {
		return model.Task{}, err
	}
	return s.withOverdue(task)
}

// UpdateTask edits an active task. The request must carry the version it
// was based on; if someone saved in between, nothing is changed and the
// latest task is returned in a ConflictError (US-06, US-09, US-10, US-19).
func (s *service) UpdateTask(_ context.Context, id int64, u model.TaskUpdate) (model.Task, error) {
	s.mtx.Lock()
	defer s.mtx.Unlock()

	task, err := s.tasks.GetOne(id)
	if err != nil {
		return model.Task{}, err
	}
	if task.State != model.StateActive {
		return model.Task{}, ErrTaskNotActive
	}

	var v ValidationError
	if u.Version < 1 {
		v.Add("version", "Version must be a positive integer.")
	}
	if u.Title != nil {
		title := checkTitle(&v, *u.Title)
		u.Title = &title
	}
	checkDescription(&v, u.Description)
	checkPriority(&v, u.Priority)
	if err := v.Err(); err != nil {
		return model.Task{}, err
	}

	if u.Version != task.Version {
		current, err := s.withOverdue(task)
		if err != nil {
			return model.Task{}, err
		}
		return model.Task{}, &ConflictError{Current: current}
	}

	// Apply only what was sent. A *Set field sent as null clears the value.
	if u.Title != nil {
		task.Title = *u.Title
	}
	if u.DescriptionSet {
		task.Description = u.Description
	}
	if u.DueDateSet {
		task.DueDate = u.DueDate
	}
	if u.PrioritySet {
		task.Priority = u.Priority
	}
	return s.save(task)
}

// MoveTask puts a task in a column, directly above beforeTaskID, or at the
// bottom when beforeTaskID is nil. It covers moving to another column and
// reordering inside the same one (US-07, US-08). No version is needed, so
// moves from two tabs at the same time both get saved (US-19).
func (s *service) MoveTask(_ context.Context, id, columnID int64, beforeTaskID *int64) (model.Task, error) {
	s.mtx.Lock()
	defer s.mtx.Unlock()

	task, err := s.tasks.GetOne(id)
	if err != nil {
		return model.Task{}, err
	}
	if task.State != model.StateActive {
		return model.Task{}, ErrTaskNotActive
	}
	columns, err := s.boards.Columns(task.BoardID)
	if err != nil {
		return model.Task{}, err
	}

	var v ValidationError
	if findColumn(columns, columnID) == nil {
		v.Add("column_id", "Column does not belong to this board.")
	}
	if beforeTaskID != nil && *beforeTaskID == id {
		v.Add("before_task_id", "A task can't be placed above itself.")
	}
	if err := v.Err(); err != nil {
		return model.Task{}, err
	}

	// The target column without the task we are moving.
	column, err := s.activeTasksIn(task.BoardID, columnID)
	if err != nil {
		return model.Task{}, err
	}
	others := []model.Task{}
	for _, t := range column {
		if t.ID != id {
			others = append(others, t)
		}
	}

	// Find where the task goes: just above beforeTaskID, or at the end.
	insertAt := len(others)
	if beforeTaskID != nil {
		insertAt = -1
		for i, t := range others {
			if t.ID == *beforeTaskID {
				insertAt = i
				break
			}
		}
		if insertAt == -1 {
			v.Add("before_task_id", "before_task_id must be an active task in the target column.")
			return model.Task{}, v.Err()
		}
	}

	now := s.timestamp()
	task.ColumnID = columnID
	task.UpdatedAt = now
	ordered := make([]model.Task, 0, len(others)+1)
	ordered = append(ordered, others[:insertAt]...)
	ordered = append(ordered, task)
	ordered = append(ordered, others[insertAt:]...)

	// Renumber the column 1024, 2048, ... and save the tasks that changed.
	for i, t := range ordered {
		position := int64(i+1) * positionStep
		if t.ID != id && t.Position == position {
			continue
		}
		t.Position = position
		if _, err := s.tasks.Update(t); err != nil {
			return model.Task{}, err
		}
		if t.ID == id {
			task = t
		}
	}

	if err := s.touchBoard(task.BoardID, now); err != nil {
		return model.Task{}, err
	}
	return s.withOverdue(task)
}

// ArchiveTask takes an active task off the board but keeps it (US-12).
func (s *service) ArchiveTask(_ context.Context, id int64) (model.Task, error) {
	return s.changeState(id, func(t *model.Task, now time.Time) error {
		if t.State != model.StateActive {
			return ErrInvalidStateTransition
		}
		t.State = model.StateArchived
		t.ArchivedAt = &now
		return nil
	})
}

// UnarchiveTask puts an archived task back at the bottom of its column (US-13).
func (s *service) UnarchiveTask(_ context.Context, id int64) (model.Task, error) {
	return s.changeState(id, func(t *model.Task, _ time.Time) error {
		if t.State != model.StateArchived {
			return ErrInvalidStateTransition
		}
		position, err := s.bottomPosition(t.BoardID, t.ColumnID)
		if err != nil {
			return err
		}
		t.State = model.StateActive
		t.ArchivedAt = nil
		t.Position = position
		return nil
	})
}

// TrashTask moves an active or archived task to the trash. It is not a
// permanent delete (US-14).
func (s *service) TrashTask(_ context.Context, id int64) (model.Task, error) {
	return s.changeState(id, func(t *model.Task, now time.Time) error {
		if t.State != model.StateActive && t.State != model.StateArchived {
			return ErrInvalidStateTransition
		}
		t.StateBeforeTrash = t.State // remember where restore sends it back
		t.State = model.StateTrashed
		t.TrashedAt = &now
		return nil
	})
}

// RestoreTask takes a task out of the trash and sends it back to where it
// was: the bottom of its column, or the archive (US-15).
func (s *service) RestoreTask(_ context.Context, id int64) (model.Task, error) {
	return s.changeState(id, func(t *model.Task, _ time.Time) error {
		if t.State != model.StateTrashed {
			return ErrInvalidStateTransition
		}
		if t.StateBeforeTrash == model.StateActive {
			position, err := s.bottomPosition(t.BoardID, t.ColumnID)
			if err != nil {
				return err
			}
			t.Position = position
		}
		t.State = t.StateBeforeTrash
		t.StateBeforeTrash = ""
		t.TrashedAt = nil
		return nil
	})
}

// DeleteTask removes a task for good. Only trashed tasks can be deleted (US-16).
func (s *service) DeleteTask(_ context.Context, id int64) error {
	s.mtx.Lock()
	defer s.mtx.Unlock()

	task, err := s.tasks.GetOne(id)
	if err != nil {
		return err
	}
	if task.State != model.StateTrashed {
		return ErrTaskNotTrashed
	}
	if err := s.tasks.Delete(id); err != nil {
		return err
	}
	return s.touchBoard(task.BoardID, s.timestamp())
}

// changeState is shared by archive, unarchive, trash and restore: load the
// task, let change() check and update the state, then save it.
func (s *service) changeState(id int64, change func(t *model.Task, now time.Time) error) (model.Task, error) {
	s.mtx.Lock()
	defer s.mtx.Unlock()

	task, err := s.tasks.GetOne(id)
	if err != nil {
		return model.Task{}, err
	}
	if err := change(&task, s.timestamp()); err != nil {
		return model.Task{}, err
	}
	return s.save(task)
}

// save stores an edited task: version + 1, new updated_at, and the board's
// updated_at is bumped too.
func (s *service) save(task model.Task) (model.Task, error) {
	now := s.timestamp()
	task.Version++
	task.UpdatedAt = now

	saved, err := s.tasks.Update(task)
	if err != nil {
		return model.Task{}, err
	}
	if err := s.touchBoard(task.BoardID, now); err != nil {
		return model.Task{}, err
	}
	return s.withOverdue(saved)
}

// withOverdue fills in IsOverdue before a task is returned.
func (s *service) withOverdue(task model.Task) (model.Task, error) {
	columns, err := s.boards.Columns(task.BoardID)
	if err != nil {
		return model.Task{}, err
	}
	task.IsOverdue = isOverdue(task, columns, s.today())
	return task, nil
}

// bottomPosition is the position for a task added at the end of a column.
func (s *service) bottomPosition(boardID, columnID int64) (int64, error) {
	tasks, err := s.activeTasksIn(boardID, columnID)
	if err != nil {
		return 0, err
	}
	if len(tasks) == 0 {
		return positionStep, nil
	}
	return tasks[len(tasks)-1].Position + positionStep, nil
}

// activeTasksIn returns the active tasks of one column, top to bottom.
func (s *service) activeTasksIn(boardID, columnID int64) ([]model.Task, error) {
	all, err := s.tasks.GetMany(boardID)
	if err != nil {
		return nil, err
	}
	tasks := []model.Task{}
	for _, t := range all {
		if t.State == model.StateActive && t.ColumnID == columnID {
			tasks = append(tasks, t)
		}
	}
	sort.Slice(tasks, func(i, j int) bool {
		if tasks[i].Position != tasks[j].Position {
			return tasks[i].Position < tasks[j].Position
		}
		return tasks[i].ID < tasks[j].ID
	})
	return tasks, nil
}

// isOverdue: the due date is before today and the task is not in Done (US-09).
func isOverdue(t model.Task, columns []model.Column, today time.Time) bool {
	if t.DueDate == nil || !t.DueDate.Before(today) {
		return false
	}
	column := findColumn(columns, t.ColumnID)
	return column != nil && column.Kind != model.ColumnDone
}

// matches says whether a task passes every filter of the list request.
func matches(t model.Task, f model.TaskFilter, query string) bool {
	if t.State != f.State {
		return false
	}
	if f.ColumnID != 0 && t.ColumnID != f.ColumnID {
		return false
	}
	if len(f.Priorities) > 0 && (t.Priority == nil || !contains(f.Priorities, *t.Priority)) {
		return false
	}
	if query != "" {
		inTitle := strings.Contains(strings.ToLower(t.Title), query)
		inDescription := t.Description != nil && strings.Contains(strings.ToLower(*t.Description), query)
		if !inTitle && !inDescription {
			return false
		}
	}
	// A due date filter only keeps tasks that have a due date in the range.
	if f.DueFrom != nil && (t.DueDate == nil || t.DueDate.Before(*f.DueFrom)) {
		return false
	}
	if f.DueTo != nil && (t.DueDate == nil || t.DueDate.After(*f.DueTo)) {
		return false
	}
	if f.Overdue && !t.IsOverdue {
		return false
	}
	return true
}

// sortTasks orders the list for each view: the board goes by column and
// position, the archive and trash show the newest first.
func sortTasks(tasks []model.Task, state string, columns []model.Column) {
	sort.Slice(tasks, func(i, j int) bool {
		a, b := tasks[i], tasks[j]
		switch state {
		case model.StateArchived:
			if !a.ArchivedAt.Equal(*b.ArchivedAt) {
				return a.ArchivedAt.After(*b.ArchivedAt)
			}
			return a.ID > b.ID
		case model.StateTrashed:
			if !a.TrashedAt.Equal(*b.TrashedAt) {
				return a.TrashedAt.After(*b.TrashedAt)
			}
			return a.ID > b.ID
		default:
			if a.ColumnID != b.ColumnID {
				return columnPosition(columns, a.ColumnID) < columnPosition(columns, b.ColumnID)
			}
			if a.Position != b.Position {
				return a.Position < b.Position
			}
			return a.ID < b.ID
		}
	})
}

func findColumn(columns []model.Column, id int64) *model.Column {
	for i := range columns {
		if columns[i].ID == id {
			return &columns[i]
		}
	}
	return nil
}

func columnPosition(columns []model.Column, id int64) int {
	if c := findColumn(columns, id); c != nil {
		return c.Position
	}
	return len(columns)
}

func contains(list []string, value string) bool {
	for _, v := range list {
		if v == value {
			return true
		}
	}
	return false
}
