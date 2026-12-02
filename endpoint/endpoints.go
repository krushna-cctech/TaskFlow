package endpoint

import (
	"context"

	"github.com/go-kit/kit/endpoint"

	"github.com/krushna-cctech/TaskFlow/model"
	"github.com/krushna-cctech/TaskFlow/service"
)

type Endpoints struct {
	CreateTask endpoint.Endpoint
	GetTask    endpoint.Endpoint
	ListTasks  endpoint.Endpoint
	UpdateTask endpoint.Endpoint
	DeleteTask endpoint.Endpoint
}

func MakeServerEndpoints(s service.Service) Endpoints {
	return Endpoints{
		CreateTask: MakeCreateTaskEndpoint(s),
		GetTask:    MakeGetTaskEndpoint(s),
		ListTasks:  MakeListTasksEndpoint(s),
		UpdateTask: MakeUpdateTaskEndpoint(s),
		DeleteTask: MakeDeleteTaskEndpoint(s),
	}
}

type CreateTaskRequest struct {
	Task model.Task
}

type IDRequest struct {
	ID int64
}

type ListTasksRequest struct {
	BoardID  int64
	ColumnID int64
	Query    string
}

type UpdateTaskRequest struct {
	ID     int64
	Update model.TaskUpdate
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

func MakeListTasksEndpoint(s service.Service) endpoint.Endpoint {
	return func(ctx context.Context, request interface{}) (interface{}, error) {
		req := request.(ListTasksRequest)
		return s.ListTasks(ctx, req.BoardID, req.ColumnID, req.Query)
	}
}

func MakeUpdateTaskEndpoint(s service.Service) endpoint.Endpoint {
	return func(ctx context.Context, request interface{}) (interface{}, error) {
		req := request.(UpdateTaskRequest)
		return s.UpdateTask(ctx, req.ID, req.Update)
	}
}

func MakeDeleteTaskEndpoint(s service.Service) endpoint.Endpoint {
	return func(ctx context.Context, request interface{}) (interface{}, error) {
		req := request.(IDRequest)
		return nil, s.DeleteTask(ctx, req.ID)
	}
}
