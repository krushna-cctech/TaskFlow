package endpoint

import (
	"github.com/go-kit/kit/endpoint"

	"github.com/krushna-cctech/TaskFlow/service"
)

// Endpoints holds one go-kit endpoint per API operation. Every endpoint has
// the same shape, func(ctx, request) (response, error), so the transport can
// treat them all the same way.
type Endpoints struct {
	// Boards
	ListBoards  endpoint.Endpoint
	CreateBoard endpoint.Endpoint
	GetBoard    endpoint.Endpoint
	RenameBoard endpoint.Endpoint
	DeleteBoard endpoint.Endpoint

	// Tasks
	ListTasks  endpoint.Endpoint
	CreateTask endpoint.Endpoint
	GetTask    endpoint.Endpoint
	UpdateTask endpoint.Endpoint
	MoveTask   endpoint.Endpoint

	// Archive and trash
	ArchiveTask   endpoint.Endpoint
	UnarchiveTask endpoint.Endpoint
	TrashTask     endpoint.Endpoint
	RestoreTask   endpoint.Endpoint
	DeleteTask    endpoint.Endpoint
	EmptyTrash    endpoint.Endpoint
}

// MakeServerEndpoints wraps every service method in an endpoint.
func MakeServerEndpoints(s service.Service) Endpoints {
	return Endpoints{
		ListBoards:  MakeListBoardsEndpoint(s),
		CreateBoard: MakeCreateBoardEndpoint(s),
		GetBoard:    MakeGetBoardEndpoint(s),
		RenameBoard: MakeRenameBoardEndpoint(s),
		DeleteBoard: MakeDeleteBoardEndpoint(s),

		ListTasks:  MakeListTasksEndpoint(s),
		CreateTask: MakeCreateTaskEndpoint(s),
		GetTask:    MakeGetTaskEndpoint(s),
		UpdateTask: MakeUpdateTaskEndpoint(s),
		MoveTask:   MakeMoveTaskEndpoint(s),

		ArchiveTask:   MakeTaskActionEndpoint(s.ArchiveTask),
		UnarchiveTask: MakeTaskActionEndpoint(s.UnarchiveTask),
		TrashTask:     MakeTaskActionEndpoint(s.TrashTask),
		RestoreTask:   MakeTaskActionEndpoint(s.RestoreTask),
		DeleteTask:    MakeDeleteTaskEndpoint(s),
		EmptyTrash:    MakeEmptyTrashEndpoint(s),
	}
}

// IDRequest is used by every request that only needs an id from the URL.
type IDRequest struct {
	ID int64
}
