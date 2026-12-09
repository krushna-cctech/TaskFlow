package repository

import (
	"errors"
	"sync"

	"github.com/krushna-cctech/TaskFlow/model"
)

var ErrTaskNotFound = errors.New("task not found")

type TaskRepository interface {
	Create(task model.Task) (model.Task, error)
	GetOne(id int64) (model.Task, error)
	GetMany(boardID int64) ([]model.Task, error)
	Update(task model.Task) (model.Task, error)
	Delete(id int64) error
	DeleteByBoard(boardID int64) error
}

// taskRepository keeps tasks in a map. Data is lost when the server stops.
type taskRepository struct {
	mtx    sync.RWMutex
	lastID int64
	tasks  map[int64]model.Task
}

func NewTaskRepository() TaskRepository {
	return &taskRepository{
		tasks: make(map[int64]model.Task),
	}
}

// Create gives the task the next id (like AUTO_INCREMENT) and saves it.
func (r *taskRepository) Create(task model.Task) (model.Task, error) {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	r.lastID++
	task.ID = r.lastID
	r.tasks[task.ID] = task
	return task, nil
}

func (r *taskRepository) GetOne(id int64) (model.Task, error) {
	r.mtx.RLock()
	defer r.mtx.RUnlock()

	task, ok := r.tasks[id]
	if !ok {
		return model.Task{}, ErrTaskNotFound
	}
	return task, nil
}

// GetMany returns every task of a board, in any order.
func (r *taskRepository) GetMany(boardID int64) ([]model.Task, error) {
	r.mtx.RLock()
	defer r.mtx.RUnlock()

	tasks := []model.Task{}
	for _, t := range r.tasks {
		if t.BoardID == boardID {
			tasks = append(tasks, t)
		}
	}
	return tasks, nil
}

func (r *taskRepository) Update(task model.Task) (model.Task, error) {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	if _, ok := r.tasks[task.ID]; !ok {
		return model.Task{}, ErrTaskNotFound
	}
	r.tasks[task.ID] = task
	return task, nil
}

func (r *taskRepository) Delete(id int64) error {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	if _, ok := r.tasks[id]; !ok {
		return ErrTaskNotFound
	}
	delete(r.tasks, id)
	return nil
}

// DeleteByBoard removes all tasks of a board, used when the board is deleted.
func (r *taskRepository) DeleteByBoard(boardID int64) error {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	for id, t := range r.tasks {
		if t.BoardID == boardID {
			delete(r.tasks, id)
		}
	}
	return nil
}
