package repository

import (
	"errors"
	"sync"

	"github.com/krushna-cctech/TaskFlow/model"
)

var ErrBoardNotFound = errors.New("board not found")

type BoardRepository interface {
	Create(board model.Board, columns []model.Column) (model.Board, []model.Column, error)
	GetOne(id int64) (model.Board, error)
	GetMany() ([]model.Board, error)
	Update(board model.Board) (model.Board, error)
	Delete(id int64) error
	Columns(boardID int64) ([]model.Column, error)
}

// boardRepository keeps boards and their columns in maps. Data is lost when
// the server stops.
type boardRepository struct {
	mtx          sync.RWMutex
	lastBoardID  int64
	lastColumnID int64
	boards       map[int64]model.Board
	columns      map[int64][]model.Column // board id -> its columns
}

func NewBoardRepository() BoardRepository {
	return &boardRepository{
		boards:  make(map[int64]model.Board),
		columns: make(map[int64][]model.Column),
	}
}

// Create saves the board and its columns together, giving each one an id,
// like inserting them in one database transaction.
func (r *boardRepository) Create(board model.Board, columns []model.Column) (model.Board, []model.Column, error) {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	r.lastBoardID++
	board.ID = r.lastBoardID
	r.boards[board.ID] = board

	saved := make([]model.Column, len(columns))
	for i, c := range columns {
		r.lastColumnID++
		c.ID = r.lastColumnID
		c.BoardID = board.ID
		saved[i] = c
	}
	r.columns[board.ID] = saved
	return board, copyColumns(saved), nil
}

func (r *boardRepository) GetOne(id int64) (model.Board, error) {
	r.mtx.RLock()
	defer r.mtx.RUnlock()

	board, ok := r.boards[id]
	if !ok {
		return model.Board{}, ErrBoardNotFound
	}
	return board, nil
}

func (r *boardRepository) GetMany() ([]model.Board, error) {
	r.mtx.RLock()
	defer r.mtx.RUnlock()

	boards := make([]model.Board, 0, len(r.boards))
	for _, b := range r.boards {
		boards = append(boards, b)
	}
	return boards, nil
}

func (r *boardRepository) Update(board model.Board) (model.Board, error) {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	if _, ok := r.boards[board.ID]; !ok {
		return model.Board{}, ErrBoardNotFound
	}
	r.boards[board.ID] = board
	return board, nil
}

// Delete removes the board and its columns (ON DELETE CASCADE in MySQL).
func (r *boardRepository) Delete(id int64) error {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	if _, ok := r.boards[id]; !ok {
		return ErrBoardNotFound
	}
	delete(r.boards, id)
	delete(r.columns, id)
	return nil
}

// Columns returns the board's columns, left to right.
func (r *boardRepository) Columns(boardID int64) ([]model.Column, error) {
	r.mtx.RLock()
	defer r.mtx.RUnlock()

	columns, ok := r.columns[boardID]
	if !ok {
		return nil, ErrBoardNotFound
	}
	return copyColumns(columns), nil
}

// copyColumns hands out a copy, so a caller can't change the stored slice.
func copyColumns(columns []model.Column) []model.Column {
	out := make([]model.Column, len(columns))
	copy(out, columns)
	return out
}
