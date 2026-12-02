package service

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/krushna-cctech/TaskFlow/model"
	"github.com/krushna-cctech/TaskFlow/repository"
)

// There are no board endpoints yet, so the API works on one built-in board
// with the three fixed columns.
const DefaultBoardID int64 = 1

var columns = []model.Column{
	{ID: 1, Kind: model.ColumnTodo, Name: "To Do"},
	{ID: 2, Kind: model.ColumnInProgress, Name: "In Progress"},
	{ID: 3, Kind: model.ColumnDone, Name: "Done"},
}

const (
	maxTitle       = 200
	maxDescription = 5000
	positionStep   = 1024 // gap between tasks so one can be put in between later
)

type Service interface {
	CreateTask(ctx context.Context, task model.Task) (model.Task, error)
	GetTask(ctx context.Context, id int64) (model.Task, error)
	ListTasks(ctx context.Context, boardID, columnID int64, query string) ([]model.Task, error)
	UpdateTask(ctx context.Context, id int64, update model.TaskUpdate) (model.Task, error)
	DeleteTask(ctx context.Context, id int64) error
}

type service struct {
	// mtx makes "read, check, write" in create and update one step, so two
	// requests can not both pass the version check.
	mtx   sync.Mutex
	tasks repository.TaskRepository
	now   func() time.Time
}

func NewService(tasks repository.TaskRepository) Service {
	return &service{tasks: tasks, now: time.Now}
}

func (s *service) CreateTask(_ context.Context, task model.Task) (model.Task, error) {
	if task.BoardID != DefaultBoardID {
		return model.Task{}, ErrBoardNotFound
	}

	var v ValidationError
	task.Title = checkTitle(&v, task.Title)
	checkDescription(&v, task.Description)
	checkPriority(&v, task.Priority)
	if findColumn(task.ColumnID) == nil {
		v.Add("column_id", "Column does not belong to this board.")
	}
	if err := v.Err(); err != nil {
		return model.Task{}, err
	}

	s.mtx.Lock()
	defer s.mtx.Unlock()

	// New tasks go to the bottom of their column.
	existing, err := s.tasks.GetMany(task.BoardID)
	if err != nil {
		return model.Task{}, err
	}
	task.Position = positionStep
	for _, t := range existing {
		if t.ColumnID == task.ColumnID && t.Position >= task.Position {
			task.Position = t.Position + positionStep
		}
	}

	now := s.timestamp()
	task.State = model.StateActive
	task.Version = 1
	task.CreatedAt = now
	task.UpdatedAt = now

	created, err := s.tasks.Create(task)
	if err != nil {
		return model.Task{}, err
	}
	return s.withOverdue(created), nil
}

func (s *service) GetTask(_ context.Context, id int64) (model.Task, error) {
	task, err := s.tasks.GetOne(id)
	if err != nil {
		return model.Task{}, err
	}
	return s.withOverdue(task), nil
}

// ListTasks returns the tasks of a board in board order. columnID 0 means
// all columns; query matches the title or description, ignoring case.
func (s *service) ListTasks(_ context.Context, boardID, columnID int64, query string) ([]model.Task, error) {
	if boardID != DefaultBoardID {
		return nil, ErrBoardNotFound
	}
	if columnID != 0 && findColumn(columnID) == nil {
		var v ValidationError
		v.Add("column_id", "Column does not belong to this board.")
		return nil, v.Err()
	}

	all, err := s.tasks.GetMany(boardID)
	if err != nil {
		return nil, err
	}

	query = strings.ToLower(strings.TrimSpace(query))
	tasks := []model.Task{}
	for _, t := range all {
		if columnID != 0 && t.ColumnID != columnID {
			continue
		}
		if query != "" && !matches(t, query) {
			continue
		}
		tasks = append(tasks, s.withOverdue(t))
	}

	sort.Slice(tasks, func(i, j int) bool {
		a, b := tasks[i], tasks[j]
		if a.ColumnID != b.ColumnID {
			return a.ColumnID < b.ColumnID
		}
		if a.Position != b.Position {
			return a.Position < b.Position
		}
		return a.ID < b.ID
	})
	return tasks, nil
}

func (s *service) UpdateTask(_ context.Context, id int64, u model.TaskUpdate) (model.Task, error) {
	s.mtx.Lock()
	defer s.mtx.Unlock()

	task, err := s.tasks.GetOne(id)
	if err != nil {
		return model.Task{}, err
	}

	var v ValidationError
	if u.Version < 1 {
		v.Add("version", "Version is required.")
	}
	if u.Title == nil && u.Description == nil && u.DueDate == nil && u.Priority == nil {
		v.Add("body", "Send at least one field to change.")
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
		return model.Task{}, &ConflictError{Current: s.withOverdue(task)}
	}

	if u.Title != nil {
		task.Title = *u.Title
	}
	if u.Description != nil {
		task.Description = u.Description
	}
	if u.DueDate != nil {
		task.DueDate = u.DueDate
	}
	if u.Priority != nil {
		task.Priority = u.Priority
	}
	task.Version++
	task.UpdatedAt = s.timestamp()

	updated, err := s.tasks.Update(task)
	if err != nil {
		return model.Task{}, err
	}
	return s.withOverdue(updated), nil
}

func (s *service) DeleteTask(_ context.Context, id int64) error {
	return s.tasks.Delete(id)
}

func (s *service) timestamp() time.Time {
	return s.now().UTC().Truncate(time.Second)
}

// withOverdue sets IsOverdue: the due date is before today and the task is
// not in the Done column.
func (s *service) withOverdue(t model.Task) model.Task {
	t.IsOverdue = false
	if t.DueDate != nil {
		today := s.now().UTC().Truncate(24 * time.Hour)
		col := findColumn(t.ColumnID)
		t.IsOverdue = t.DueDate.Before(today) && col != nil && col.Kind != model.ColumnDone
	}
	return t
}

func findColumn(id int64) *model.Column {
	for i := range columns {
		if columns[i].ID == id {
			return &columns[i]
		}
	}
	return nil
}

func matches(t model.Task, query string) bool {
	if strings.Contains(strings.ToLower(t.Title), query) {
		return true
	}
	return t.Description != nil && strings.Contains(strings.ToLower(*t.Description), query)
}

func checkTitle(v *ValidationError, title string) string {
	title = strings.TrimSpace(title)
	switch {
	case title == "":
		v.Add("title", "Title is required.")
	case utf8.RuneCountInString(title) > maxTitle:
		v.Add("title", "Title must be at most 200 characters.")
	}
	return title
}

func checkDescription(v *ValidationError, description *string) {
	if description != nil && utf8.RuneCountInString(*description) > maxDescription {
		v.Add("description", "Description must be at most 5000 characters.")
	}
}

func checkPriority(v *ValidationError, priority *string) {
	if priority == nil {
		return
	}
	switch *priority {
	case model.PriorityLow, model.PriorityMedium, model.PriorityHigh:
	default:
		v.Add("priority", "Priority must be low, medium or high.")
	}
}
