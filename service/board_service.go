package service

import (
	"context"
	"sort"

	"github.com/krushna-cctech/TaskFlow/model"
)

// ListBoards returns all boards, most recently updated first (US-02).
func (s *service) ListBoards(_ context.Context) ([]model.Board, error) {
	s.mtx.RLock()
	defer s.mtx.RUnlock()

	boards, err := s.boards.GetMany()
	if err != nil {
		return nil, err
	}
	sort.Slice(boards, func(i, j int) bool {
		if !boards[i].UpdatedAt.Equal(boards[j].UpdatedAt) {
			return boards[i].UpdatedAt.After(boards[j].UpdatedAt)
		}
		return boards[i].ID > boards[j].ID
	})
	return boards, nil
}

// CreateBoard makes a board with the three fixed columns (US-01).
func (s *service) CreateBoard(_ context.Context, name string) (model.BoardDetails, error) {
	name, err := checkBoardName(name)
	if err != nil {
		return model.BoardDetails{}, err
	}

	s.mtx.Lock()
	defer s.mtx.Unlock()

	now := s.timestamp()
	columns := []model.Column{
		{Kind: model.ColumnTodo, Name: "To Do", Position: 0},
		{Kind: model.ColumnInProgress, Name: "In Progress", Position: 1},
		{Kind: model.ColumnDone, Name: "Done", Position: 2},
	}
	board, columns, err := s.boards.Create(model.Board{Name: name, CreatedAt: now, UpdatedAt: now}, columns)
	if err != nil {
		return model.BoardDetails{}, err
	}
	return model.BoardDetails{Board: board, Columns: columns}, nil
}

// GetBoard returns the board with its columns and task counts (US-01, US-17).
func (s *service) GetBoard(_ context.Context, id int64) (model.BoardDetails, error) {
	s.mtx.RLock()
	defer s.mtx.RUnlock()

	return s.boardDetails(id)
}

// RenameBoard changes the board name, same rules as create (US-03).
func (s *service) RenameBoard(_ context.Context, id int64, name string) (model.BoardDetails, error) {
	s.mtx.Lock()
	defer s.mtx.Unlock()

	board, err := s.boards.GetOne(id)
	if err != nil {
		return model.BoardDetails{}, err
	}
	name, err = checkBoardName(name)
	if err != nil {
		return model.BoardDetails{}, err
	}

	board.Name = name
	board.UpdatedAt = s.timestamp()
	if _, err := s.boards.Update(board); err != nil {
		return model.BoardDetails{}, err
	}
	return s.boardDetails(id)
}

// DeleteBoard removes the board and all its tasks, but only when the typed
// name matches the board name exactly (US-18, second confirmation).
func (s *service) DeleteBoard(_ context.Context, id int64, confirmName string) error {
	s.mtx.Lock()
	defer s.mtx.Unlock()

	board, err := s.boards.GetOne(id)
	if err != nil {
		return err
	}
	if err := checkConfirmName(confirmName); err != nil {
		return err
	}
	if confirmName != board.Name {
		return ErrConfirmNameMismatch
	}

	// Tasks first, then the board and its columns, like ON DELETE CASCADE.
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

	// Only an actual change counts as an update of the board.
	if deleted > 0 {
		if err := s.touchBoard(boardID, s.timestamp()); err != nil {
			return deleted, err
		}
	}
	return deleted, nil
}

// boardDetails loads a board, its columns and counts its tasks per state.
func (s *service) boardDetails(id int64) (model.BoardDetails, error) {
	board, err := s.boards.GetOne(id)
	if err != nil {
		return model.BoardDetails{}, err
	}
	columns, err := s.boards.Columns(id)
	if err != nil {
		return model.BoardDetails{}, err
	}
	tasks, err := s.tasks.GetMany(id)
	if err != nil {
		return model.BoardDetails{}, err
	}

	details := model.BoardDetails{Board: board, Columns: columns}
	for _, t := range tasks {
		switch t.State {
		case model.StateActive:
			details.Counts.Active++
		case model.StateArchived:
			details.Counts.Archived++
		case model.StateTrashed:
			details.Counts.Trashed++
		}
	}
	return details, nil
}
