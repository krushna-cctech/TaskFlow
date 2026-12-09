package service

import (
	"context"
	"sort"

	"github.com/krushna-cctech/TaskFlow/model"
)

// ListBoards returns all boards, oldest first (US-02).
func (s *service) ListBoards(_ context.Context) ([]model.Board, error) {
	s.mtx.RLock()
	defer s.mtx.RUnlock()

	boards, err := s.boards.GetMany()
	if err != nil {
		return nil, err
	}
	sort.Slice(boards, func(i, j int) bool { return boards[i].ID < boards[j].ID })
	return boards, nil
}

// CreateBoard makes a new board (US-01).
func (s *service) CreateBoard(_ context.Context, name string) (model.Board, error) {
	name, err := checkBoardName(name)
	if err != nil {
		return model.Board{}, err
	}

	s.mtx.Lock()
	defer s.mtx.Unlock()

	now := s.timestamp()
	return s.boards.Create(model.Board{Name: name, CreatedAt: now, UpdatedAt: now})
}

func (s *service) GetBoard(_ context.Context, id int64) (model.Board, error) {
	s.mtx.RLock()
	defer s.mtx.RUnlock()

	return s.boards.GetOne(id)
}

// RenameBoard changes the board name, same rules as create (US-03).
func (s *service) RenameBoard(_ context.Context, id int64, name string) (model.Board, error) {
	s.mtx.Lock()
	defer s.mtx.Unlock()

	board, err := s.boards.GetOne(id)
	if err != nil {
		return model.Board{}, err
	}
	name, err = checkBoardName(name)
	if err != nil {
		return model.Board{}, err
	}

	board.Name = name
	board.UpdatedAt = s.timestamp()
	return s.boards.Update(board)
}

// DeleteBoard removes the board and all its tasks, whatever their state (US-18).
func (s *service) DeleteBoard(_ context.Context, id int64) error {
	s.mtx.Lock()
	defer s.mtx.Unlock()

	if _, err := s.boards.GetOne(id); err != nil {
		return err
	}
	// Tasks first, then the board, like ON DELETE CASCADE.
	if err := s.tasks.DeleteByBoard(id); err != nil {
		return err
	}
	return s.boards.Delete(id)
}

// EmptyTrash permanently deletes every trashed task on the board and says
// how many were removed (US-17).
func (s *service) EmptyTrash(_ context.Context, boardID int64) (int, error) {
	s.mtx.Lock()
	defer s.mtx.Unlock()

	if _, err := s.boards.GetOne(boardID); err != nil {
		return 0, err
	}
	tasks, err := s.tasks.GetMany(boardID)
	if err != nil {
		return 0, err
	}

	deleted := 0
	for _, t := range tasks {
		if t.State != model.StateTrashed {
			continue
		}
		if err := s.tasks.Delete(t.ID); err != nil {
			return deleted, err
		}
		deleted++
	}
	return deleted, nil
}
