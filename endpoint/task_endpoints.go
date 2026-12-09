package endpoint

import (
	"context"

	"github.com/go-kit/kit/endpoint"

	"github.com/krushna-cctech/TaskFlow/model"
	"github.com/krushna-cctech/TaskFlow/service"
)

type ListTasksRequest struct {
	BoardID int64
	Filter  model.TaskFilter
}

type CreateTaskRequest struct {
	Task model.Task
}

type UpdateTaskRequest struct {
	ID     int64
	Update model.TaskUpdate
}

type MoveTaskRequest struct {
	ID           int64
	ColumnID     int64
	BeforeTaskID *int64 // nil = bottom of the column
}

func MakeListTasksEndpoint(s service.Service) endpoint.Endpoint {
	return func(ctx context.Context, request interface{}) (interface{}, error) {
		req := request.(ListTasksRequest)
		return s.ListTasks(ctx, req.BoardID, req.Filter)
	}
}

func MakeCreateTaskEndpoint(s service.Service) endpoint.Endpoint {
	return func(ctx context.Context, request interface{}) (interface{}, error) {
		req := request.(CreateTaskRequest)
		return s.CreateTask(ctx, req.Task)
	}
}

func MakeGetTaskEndpoint(s service.Service) endpoint.Endpoint {
	return func(ctx context.Context, request interface{}) (interface{}, error) {
		req := request.(IDRequest)
		return s.GetTask(ctx, req.ID)
	}
}

func MakeUpdateTaskEndpoint(s service.Service) endpoint.Endpoint {
	return func(ctx context.Context, request interface{}) (interface{}, error) {
		req := request.(UpdateTaskRequest)
		return s.UpdateTask(ctx, req.ID, req.Update)
	}
}

func MakeMoveTaskEndpoint(s service.Service) endpoint.Endpoint {
	return func(ctx context.Context, request interface{}) (interface{}, error) {
		req := request.(MoveTaskRequest)
		return s.MoveTask(ctx, req.ID, req.ColumnID, req.BeforeTaskID)
	}
}

func MakeDeleteTaskEndpoint(s service.Service) endpoint.Endpoint {
	return func(ctx context.Context, request interface{}) (interface{}, error) {
		req := request.(IDRequest)
		return nil, s.DeleteTask(ctx, req.ID)
	}
}

// MakeTaskActionEndpoint is shared by archive, unarchive, trash and restore.
// They all take a task id and return the task in its new state, so one
// endpoint maker is enough: pass it the service method to call.
func MakeTaskActionEndpoint(action func(ctx context.Context, id int64) (model.Task, error)) endpoint.Endpoint {
	return func(ctx context.Context, request interface{}) (interface{}, error) {
		req := request.(IDRequest)
		return action(ctx, req.ID)
	}
}
