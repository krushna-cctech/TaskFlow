package repository

import (
	"errors"
	"sync"

	"github.com/krushna-cctech/TaskFlow/model"
)

var ErrBoardNotFound = errors.New("board not found")

type BoardRepository interface {
	Create(board model.Board) (model.Board, error)
	GetOne(id int64) (model.Board, error)
	GetMany() ([]model.Board, error)
	Update(board model.Board) (model.Board, error)
	Delete(id int64) error
}

// boardRepository keeps boards in a map. Data is lost when the server stops.
type boardRepository struct {
	mtx    sync.RWMutex
	lastID int64
	boards map[int64]model.Board
}

func NewBoardRepository() BoardRepository {
	return &boardRepository{
		boards: make(map[int64]model.Board),
	}
}

// Create gives the board the next id (like AUTO_INCREMENT) and saves it.
func (r *boardRepository) Create(board model.Board) (model.Board, error) {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	r.lastID++
	board.ID = r.lastID
	r.boards[board.ID] = board
	return board, nil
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

func (r *boardRepository) Delete(id int64) error {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	if _, ok := r.boards[id]; !ok {
		return ErrBoardNotFound
	}
	delete(r.boards, id)
	return nil
}
