package service

import (
	"context"
	"sync"
	"time"

	"github.com/krushna-cctech/TaskFlow/model"
	"github.com/krushna-cctech/TaskFlow/repository"
)

// Service is everything the Task Flow API can do. It knows nothing about
// HTTP: it gets plain Go values and returns models or errors.
type Service interface {
	// Boards
	ListBoards(ctx context.Context) ([]model.Board, error)
	CreateBoard(ctx context.Context, name string) (model.BoardDetails, error)
	GetBoard(ctx context.Context, id int64) (model.BoardDetails, error)
	RenameBoard(ctx context.Context, id int64, name string) (model.BoardDetails, error)
	DeleteBoard(ctx context.Context, id int64, confirmName string) error

	// Tasks
	ListTasks(ctx context.Context, boardID int64, filter model.TaskFilter) (model.TaskPage, error)
	CreateTask(ctx context.Context, task model.Task) (model.Task, error)
	GetTask(ctx context.Context, id int64) (model.Task, error)
	UpdateTask(ctx context.Context, id int64, update model.TaskUpdate) (model.Task, error)
	MoveTask(ctx context.Context, id, columnID int64, beforeTaskID *int64) (model.Task, error)

	// Archive and trash
	ArchiveTask(ctx context.Context, id int64) (model.Task, error)
	UnarchiveTask(ctx context.Context, id int64) (model.Task, error)
	TrashTask(ctx context.Context, id int64) (model.Task, error)
	RestoreTask(ctx context.Context, id int64) (model.Task, error)
	DeleteTask(ctx context.Context, id int64) error
	EmptyTrash(ctx context.Context, boardID int64) (int, error)
}

type service struct {
	// mtx makes every change one step: reads take RLock, changes take Lock.
	// The repositories lock each map call; this lock covers changes that
	// read, check and then write (version check, moving tasks, cascades).
	mtx    sync.RWMutex
	boards repository.BoardRepository
	tasks  repository.TaskRepository
	now    func() time.Time // a field, so tests can use a fixed clock
}

func NewService(boards repository.BoardRepository, tasks repository.TaskRepository) Service {
	return &service{boards: boards, tasks: tasks, now: time.Now}
}

// timestamp is "now" in UTC, without fractions of a second (MySQL datetime).
func (s *service) timestamp() time.Time {
	return s.now().UTC().Truncate(time.Second)
}

// today is midnight UTC of the current day, used for the overdue check.
func (s *service) today() time.Time {
	return s.now().UTC().Truncate(24 * time.Hour)
}

// touchBoard bumps the board's updated_at, so the board list shows the most
// recently worked-on board first (US-02).
func (s *service) touchBoard(boardID int64, now time.Time) error {
	board, err := s.boards.GetOne(boardID)
	if err != nil {
		return err
	}
	board.UpdatedAt = now
	_, err = s.boards.Update(board)
	return err
}
