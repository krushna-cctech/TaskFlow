package service

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	api "github.com/krushna-cctech/TaskFlow/internal/api/generated"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

var (
	ErrNotFound          = errors.New("resource not found")
	ErrValidation        = errors.New("validation failed")
	ErrTaskNotActive     = errors.New("task is not active")
	ErrInvalidTransition = errors.New("invalid task state transition")
	ErrTaskNotTrashed    = errors.New("task is not trashed")
	ErrVersionConflict   = errors.New("task version conflict")
	ErrConfirmName       = errors.New("confirmation name does not match")
)

type FieldError struct {
	Field   string
	Message string
}

func (e *FieldError) Error() string { return e.Message }
func (e *FieldError) Unwrap() error { return ErrValidation }

type UpdateTaskInput struct {
	Version int
	Title   *string

	DescriptionSet bool
	Description    *string
	AssigneeSet    bool
	AssigneeID     *int64
	DueDateSet     bool
	DueDate        *time.Time
	PrioritySet    bool
	Priority       *api.TaskPriority
}

type TaskFilters struct {
	State      api.TaskState
	Query      string
	ColumnID   int64
	AssigneeID *int64
	Unassigned bool
	Priorities []api.TaskPriority
	DueFrom    *time.Time
	DueTo      *time.Time
	Overdue    *bool
	Limit      int
	Cursor     string
}

type Service struct {
	mu sync.RWMutex

	nextBoardID      int64
	nextColumnID     int64
	nextTaskID       int64
	boards           map[int64]api.Board
	tasks            map[int64]api.Task
	stateBeforeTrash map[int64]api.TaskState
}

func New() *Service {
	return &Service{
		boards:           make(map[int64]api.Board),
		tasks:            make(map[int64]api.Task),
		stateBeforeTrash: make(map[int64]api.TaskState),
	}
}

func (s *Service) ListBoards() []api.BoardSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()

	boards := make([]api.BoardSummary, 0, len(s.boards))
	for _, board := range s.boards {
		boards = append(boards, s.boardSummaryLocked(board))
	}
	sort.Slice(boards, func(i, j int) bool {
		return boards[i].UpdatedAt.After(boards[j].UpdatedAt)
	})
	return boards
}

func (s *Service) CreateBoard(name string) (api.Board, error) {
	name, err := validateBoardName(name)
	if err != nil {
		return api.Board{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	s.nextBoardID++
	boardID := s.nextBoardID
	columns := make([]api.Column, 0, 3)
	for position, column := range []struct {
		kind api.ColumnKind
		name string
	}{
		{kind: api.Todo, name: "To Do"},
		{kind: api.InProgress, name: "In Progress"},
		{kind: api.Done, name: "Done"},
	} {
		s.nextColumnID++
		columns = append(columns, api.Column{
			Id:       s.nextColumnID,
			Kind:     column.kind,
			Name:     column.name,
			Position: position,
		})
	}

	owner := demoUser()
	board := api.Board{
		Id:         boardID,
		Name:       name,
		Owner:      owner,
		MyRole:     api.BoardRoleOwner,
		Visibility: api.Private,
		Columns:    columns,
		Members: []api.Member{{
			User:     owner,
			Role:     api.BoardRoleOwner,
			JoinedAt: now,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.boards[boardID] = board
	return board, nil
}

func (s *Service) GetBoard(id int64) (api.Board, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	board, ok := s.boards[id]
	if !ok {
		return api.Board{}, ErrNotFound
	}
	return s.boardWithCountsLocked(board), nil
}

func (s *Service) RenameBoard(id int64, name string) (api.Board, error) {
	name, err := validateBoardName(name)
	if err != nil {
		return api.Board{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	board, ok := s.boards[id]
	if !ok {
		return api.Board{}, ErrNotFound
	}
	board.Name = name
	board.UpdatedAt = time.Now().UTC()
	s.boards[id] = board
	return s.boardWithCountsLocked(board), nil
}

func (s *Service) DeleteBoard(id int64, confirmName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	board, ok := s.boards[id]
	if !ok {
		return ErrNotFound
	}
	if confirmName != board.Name {
		return ErrConfirmName
	}
	delete(s.boards, id)
	for taskID, task := range s.tasks {
		if task.BoardId == id {
			delete(s.tasks, taskID)
			delete(s.stateBeforeTrash, taskID)
		}
	}
	return nil
}

func (s *Service) CreateTask(boardID int64, input api.CreateTaskRequest) (api.Task, error) {
	title, err := validateTaskTitle(input.Title)
	if err != nil {
		return api.Task{}, err
	}
	if input.Description != nil && len([]rune(*input.Description)) > 5000 {
		return api.Task{}, &FieldError{Field: "description", Message: "Description must be at most 5000 characters."}
	}
	if input.Priority != nil && !validPriority(*input.Priority) {
		return api.Task{}, &FieldError{Field: "priority", Message: "Priority must be low, medium, or high."}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	board, ok := s.boards[boardID]
	if !ok {
		return api.Task{}, ErrNotFound
	}
	if !boardHasColumn(board, input.ColumnId) {
		return api.Task{}, &FieldError{Field: "column_id", Message: "Column does not belong to this board."}
	}
	if input.AssigneeId != nil && *input.AssigneeId != 1 {
		return api.Task{}, &FieldError{Field: "assignee_id", Message: "Assignee must be a board member."}
	}

	now := time.Now().UTC()
	s.nextTaskID++
	var description *string
	if input.Description != nil {
		value := *input.Description
		description = &value
	}
	var dueDate *openapi_types.Date
	if input.DueDate != nil {
		date := *input.DueDate
		dueDate = &date
	}
	task := api.Task{
		Id:          s.nextTaskID,
		BoardId:     boardID,
		ColumnId:    input.ColumnId,
		Title:       title,
		Description: description,
		DueDate:     dueDate,
		Priority:    input.Priority,
		State:       api.Active,
		Position:    s.nextPositionLocked(input.ColumnId),
		Version:     1,
		CreatedBy:   demoUser(),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if input.AssigneeId != nil {
		user := demoUser()
		task.Assignee = &user
	}
	s.tasks[task.Id] = task
	board.UpdatedAt = now
	s.boards[boardID] = board
	return s.decorateTask(task), nil
}

func (s *Service) ListTasks(boardID int64, filters TaskFilters) (api.TaskPage, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if _, ok := s.boards[boardID]; !ok {
		return api.TaskPage{}, ErrNotFound
	}
	state := filters.State
	if state == "" {
		state = api.Active
	}
	if state != api.Active && state != api.Archived && state != api.Trashed {
		return api.TaskPage{}, &FieldError{Field: "state", Message: "State must be active, archived, or trashed."}
	}

	query := strings.ToLower(strings.TrimSpace(filters.Query))
	if len([]rune(query)) > 200 {
		return api.TaskPage{}, &FieldError{Field: "q", Message: "Search text must be at most 200 characters."}
	}
	if filters.ColumnID != 0 && !boardHasColumn(s.boards[boardID], filters.ColumnID) {
		return api.TaskPage{}, &FieldError{Field: "column_id", Message: "Column does not belong to this board."}
	}
	if filters.AssigneeID != nil && filters.Unassigned {
		return api.TaskPage{}, &FieldError{Field: "unassigned", Message: "assignee_id and unassigned cannot be used together."}
	}
	if filters.DueFrom != nil && filters.DueTo != nil && filters.DueFrom.After(*filters.DueTo) {
		return api.TaskPage{}, &FieldError{Field: "due_from", Message: "due_from must be on or before due_to."}
	}
	for _, priority := range filters.Priorities {
		if !validPriority(priority) {
			return api.TaskPage{}, &FieldError{Field: "priority", Message: "Priority must be low, medium, or high."}
		}
	}
	items := make([]api.Task, 0)
	for _, task := range s.tasks {
		if task.BoardId != boardID || task.State != state {
			continue
		}
		if filters.ColumnID != 0 && task.ColumnId != filters.ColumnID {
			continue
		}
		if filters.AssigneeID != nil && (task.Assignee == nil || task.Assignee.Id != *filters.AssigneeID) {
			continue
		}
		if filters.Unassigned && task.Assignee != nil {
			continue
		}
		if len(filters.Priorities) > 0 && !containsPriority(filters.Priorities, task.Priority) {
			continue
		}
		if (filters.DueFrom != nil || filters.DueTo != nil) && task.DueDate == nil {
			continue
		}
		if task.DueDate != nil {
			due := dateOnly(task.DueDate.Time)
			if filters.DueFrom != nil && due.Before(dateOnly(*filters.DueFrom)) {
				continue
			}
			if filters.DueTo != nil && due.After(dateOnly(*filters.DueTo)) {
				continue
			}
		}
		if filters.Overdue != nil && s.decorateTask(task).IsOverdue != *filters.Overdue {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(task.Title+" "+stringValue(task.Description)), query) {
			continue
		}
		items = append(items, s.decorateTask(task))
	}
	sort.Slice(items, func(i, j int) bool {
		leftColumn, rightColumn := columnPosition(s.boards[boardID], items[i].ColumnId), columnPosition(s.boards[boardID], items[j].ColumnId)
		if state != api.Active {
			if state == api.Archived && items[i].ArchivedAt != nil && items[j].ArchivedAt != nil {
				return items[i].ArchivedAt.After(*items[j].ArchivedAt)
			}
			if state == api.Trashed && items[i].TrashedAt != nil && items[j].TrashedAt != nil {
				return items[i].TrashedAt.After(*items[j].TrashedAt)
			}
		}
		if leftColumn != rightColumn {
			return leftColumn < rightColumn
		}
		if items[i].Position != items[j].Position {
			return items[i].Position < items[j].Position
		}
		return items[i].Id < items[j].Id
	})

	limit := filters.Limit
	if limit == 0 {
		limit = 50
	}
	if limit < 1 || limit > 200 {
		return api.TaskPage{}, &FieldError{Field: "limit", Message: "Limit must be between 1 and 200."}
	}
	start := 0
	if filters.Cursor != "" {
		if _, err := fmt.Sscanf(filters.Cursor, "%d", &start); err != nil || start < 0 || start > len(items) || filters.Cursor != fmt.Sprintf("%d", start) {
			return api.TaskPage{}, &FieldError{Field: "cursor", Message: "Cursor is invalid."}
		}
	}
	end := start + limit
	var next *string
	if end < len(items) {
		cursor := fmt.Sprintf("%d", end)
		next = &cursor
	} else {
		end = len(items)
	}
	return api.TaskPage{Items: items[start:end], NextCursor: next}, nil
}

func (s *Service) GetTask(id int64) (api.TaskDetail, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	task, ok := s.tasks[id]
	if !ok {
		return api.TaskDetail{}, ErrNotFound
	}
	return taskDetail(s.decorateTask(task)), nil
}

func (s *Service) UpdateTask(id int64, input UpdateTaskInput) (api.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	task, ok := s.tasks[id]
	if !ok {
		return api.Task{}, ErrNotFound
	}
	if task.State != api.Active {
		return api.Task{}, ErrTaskNotActive
	}
	if input.Version != task.Version {
		return s.decorateTask(task), ErrVersionConflict
	}
	if input.Title != nil {
		title, err := validateTaskTitle(*input.Title)
		if err != nil {
			return api.Task{}, err
		}
		task.Title = title
	}
	if input.DescriptionSet {
		if input.Description != nil && len([]rune(*input.Description)) > 5000 {
			return api.Task{}, &FieldError{Field: "description", Message: "Description must be at most 5000 characters."}
		}
		task.Description = input.Description
	}
	if input.AssigneeSet {
		if input.AssigneeID != nil && *input.AssigneeID != 1 {
			return api.Task{}, &FieldError{Field: "assignee_id", Message: "Assignee must be a board member."}
		}
		task.Assignee = nil
		if input.AssigneeID != nil {
			user := demoUser()
			task.Assignee = &user
		}
	}
	if input.DueDateSet {
		task.DueDate = nil
		if input.DueDate != nil {
			date := openapi_types.Date{Time: *input.DueDate}
			task.DueDate = &date
		}
	}
	if input.PrioritySet {
		if input.Priority != nil && !validPriority(*input.Priority) {
			return api.Task{}, &FieldError{Field: "priority", Message: "Priority must be low, medium, or high."}
		}
		task.Priority = input.Priority
	}
	task.Version++
	task.UpdatedAt = time.Now().UTC()
	s.tasks[id] = task
	s.bumpBoardLocked(task.BoardId, task.UpdatedAt)
	return s.decorateTask(task), nil
}

func (s *Service) MoveTask(id, columnID int64, beforeTaskID *int64) (api.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	task, ok := s.tasks[id]
	if !ok {
		return api.Task{}, ErrNotFound
	}
	if task.State != api.Active {
		return api.Task{}, ErrTaskNotActive
	}
	board := s.boards[task.BoardId]
	if !boardHasColumn(board, columnID) {
		return api.Task{}, &FieldError{Field: "column_id", Message: "Column does not belong to this board."}
	}

	sourceColumnID := task.ColumnId
	target := make([]api.Task, 0)
	for _, other := range s.tasks {
		if other.BoardId == task.BoardId && other.ColumnId == columnID && other.State == api.Active && other.Id != id {
			target = append(target, other)
		}
	}
	sort.Slice(target, func(i, j int) bool { return target[i].Position < target[j].Position })
	insertAt := len(target)
	if beforeTaskID != nil {
		insertAt = -1
		for i, other := range target {
			if other.Id == *beforeTaskID {
				insertAt = i
				break
			}
		}
		if insertAt < 0 {
			return api.Task{}, &FieldError{Field: "before_task_id", Message: "Target task must be active in the destination column."}
		}
	}
	task.ColumnId = columnID
	target = append(target, api.Task{})
	copy(target[insertAt+1:], target[insertAt:])
	target[insertAt] = task
	for i := range target {
		target[i].Position = int64(i+1) * 1024
		if target[i].Id == id {
			task.Position = target[i].Position
		}
		s.tasks[target[i].Id] = target[i]
	}
	if sourceColumnID != columnID {
		source := make([]api.Task, 0)
		for _, other := range s.tasks {
			if other.BoardId == task.BoardId && other.ColumnId == sourceColumnID && other.State == api.Active {
				source = append(source, other)
			}
		}
		sort.Slice(source, func(i, j int) bool { return source[i].Position < source[j].Position })
		for i := range source {
			source[i].Position = int64(i+1) * 1024
			s.tasks[source[i].Id] = source[i]
		}
	}
	task.UpdatedAt = time.Now().UTC()
	s.tasks[id] = task
	s.bumpBoardLocked(task.BoardId, task.UpdatedAt)
	return s.decorateTask(task), nil
}

func (s *Service) ChangeTaskState(id int64, action string) (api.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	task, ok := s.tasks[id]
	if !ok {
		return api.Task{}, ErrNotFound
	}
	now := time.Now().UTC()
	switch action {
	case "archive":
		if task.State != api.Active {
			return api.Task{}, ErrInvalidTransition
		}
		task.State = api.Archived
		task.ArchivedAt = &now
		actor := demoUser()
		task.ArchivedBy = &actor
	case "unarchive":
		if task.State != api.Archived {
			return api.Task{}, ErrInvalidTransition
		}
		task.State = api.Active
		task.ArchivedAt = nil
		task.ArchivedBy = nil
		task.Position = s.nextPositionLocked(task.ColumnId)
	case "trash":
		if task.State != api.Active && task.State != api.Archived {
			return api.Task{}, ErrInvalidTransition
		}
		s.stateBeforeTrash[id] = task.State
		task.State = api.Trashed
		task.TrashedAt = &now
		actor := demoUser()
		task.TrashedBy = &actor
	case "restore":
		previousState, ok := s.stateBeforeTrash[id]
		if task.State != api.Trashed || !ok {
			return api.Task{}, ErrInvalidTransition
		}
		task.State = previousState
		delete(s.stateBeforeTrash, id)
		task.TrashedAt = nil
		task.TrashedBy = nil
		if task.State == api.Active {
			task.Position = s.nextPositionLocked(task.ColumnId)
		}
	default:
		return api.Task{}, fmt.Errorf("unknown task action %q", action)
	}
	task.UpdatedAt = now
	s.tasks[id] = task
	s.bumpBoardLocked(task.BoardId, now)
	return s.decorateTask(task), nil
}

func (s *Service) DeleteTask(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	task, ok := s.tasks[id]
	if !ok {
		return ErrNotFound
	}
	if task.State != api.Trashed {
		return ErrTaskNotTrashed
	}
	delete(s.tasks, id)
	delete(s.stateBeforeTrash, id)
	s.bumpBoardLocked(task.BoardId, time.Now().UTC())
	return nil
}

func (s *Service) EmptyTrash(boardID int64) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.boards[boardID]; !ok {
		return 0, ErrNotFound
	}
	deleted := 0
	for id, task := range s.tasks {
		if task.BoardId == boardID && task.State == api.Trashed {
			delete(s.tasks, id)
			delete(s.stateBeforeTrash, id)
			deleted++
		}
	}
	s.bumpBoardLocked(boardID, time.Now().UTC())
	return deleted, nil
}

func (s *Service) boardSummaryLocked(board api.Board) api.BoardSummary {
	return api.BoardSummary{
		Id:          board.Id,
		Name:        board.Name,
		Owner:       board.Owner,
		MyRole:      board.MyRole,
		Visibility:  board.Visibility,
		MemberCount: len(board.Members),
		UpdatedAt:   board.UpdatedAt,
	}
}

func (s *Service) boardWithCountsLocked(board api.Board) api.Board {
	board.TaskCounts = struct {
		Active   int `json:"active"`
		Archived int `json:"archived"`
		Trashed  int `json:"trashed"`
	}{}
	for _, task := range s.tasks {
		if task.BoardId != board.Id {
			continue
		}
		switch task.State {
		case api.Active:
			board.TaskCounts.Active++
		case api.Archived:
			board.TaskCounts.Archived++
		case api.Trashed:
			board.TaskCounts.Trashed++
		}
	}
	return board
}

func (s *Service) decorateTask(task api.Task) api.Task {
	if task.DueDate == nil {
		task.IsOverdue = false
		return task
	}
	dueDate := task.DueDate.UTC()
	today := time.Now().UTC()
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	task.IsOverdue = dueDate.Before(today) &&
		columnKind(s.boards[task.BoardId], task.ColumnId) != api.Done
	return task
}

func (s *Service) nextPositionLocked(columnID int64) int64 {
	var max int64
	for _, task := range s.tasks {
		if task.ColumnId == columnID && task.State == api.Active && task.Position > max {
			max = task.Position
		}
	}
	return max + 1024
}

func (s *Service) bumpBoardLocked(id int64, at time.Time) {
	board, ok := s.boards[id]
	if ok {
		board.UpdatedAt = at
		s.boards[id] = board
	}
}

func validateBoardName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 100 {
		return "", &FieldError{Field: "name", Message: "Name is required and must be at most 100 characters."}
	}
	return name, nil
}

func validateTaskTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" || len([]rune(title)) > 200 {
		return "", &FieldError{Field: "title", Message: "Title is required and must be at most 200 characters."}
	}
	return title, nil
}

func validPriority(priority api.TaskPriority) bool {
	return priority == "low" || priority == "medium" || priority == "high"
}

func containsPriority(priorities []api.TaskPriority, taskPriority *api.TaskPriority) bool {
	if taskPriority == nil {
		return false
	}
	for _, priority := range priorities {
		if priority == *taskPriority {
			return true
		}
	}
	return false
}

func dateOnly(date time.Time) time.Time {
	date = date.UTC()
	return time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
}

func boardHasColumn(board api.Board, columnID int64) bool {
	for _, column := range board.Columns {
		if column.Id == columnID {
			return true
		}
	}
	return false
}

func columnPosition(board api.Board, columnID int64) int {
	for _, column := range board.Columns {
		if column.Id == columnID {
			return column.Position
		}
	}
	return len(board.Columns)
}

func columnKind(board api.Board, columnID int64) api.ColumnKind {
	for _, column := range board.Columns {
		if column.Id == columnID {
			return column.Kind
		}
	}
	return ""
}

func taskDetail(task api.Task) api.TaskDetail {
	return api.TaskDetail{
		ArchivedAt:        task.ArchivedAt,
		ArchivedBy:        task.ArchivedBy,
		Assignee:          task.Assignee,
		BoardId:           task.BoardId,
		ChecklistItems:    []api.ChecklistItem{},
		ChecklistProgress: task.ChecklistProgress,
		ColumnId:          task.ColumnId,
		CommentCount:      task.CommentCount,
		CreatedAt:         task.CreatedAt,
		CreatedBy:         task.CreatedBy,
		Description:       task.Description,
		DueDate:           task.DueDate,
		Id:                task.Id,
		IsOverdue:         task.IsOverdue,
		Position:          task.Position,
		Priority:          task.Priority,
		State:             task.State,
		Title:             task.Title,
		TrashedAt:         task.TrashedAt,
		TrashedBy:         task.TrashedBy,
		UpdatedAt:         task.UpdatedAt,
		UpdatedBy:         task.UpdatedBy,
		Version:           task.Version,
	}
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func demoUser() api.UserSummary {
	return api.UserSummary{Id: 1, Name: "Local demo user"}
}
