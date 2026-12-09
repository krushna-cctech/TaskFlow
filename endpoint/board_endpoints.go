package endpoint

import (
	"context"

	"github.com/go-kit/kit/endpoint"

	"github.com/krushna-cctech/TaskFlow/service"
)

// BoardNameRequest is used by create (ID is not set) and by rename.
type BoardNameRequest struct {
	ID   int64
	Name string
}

type DeleteBoardRequest struct {
	ID          int64
	ConfirmName string
}

type EmptyTrashResponse struct {
	DeletedCount int
}

func MakeListBoardsEndpoint(s service.Service) endpoint.Endpoint {
	return func(ctx context.Context, _ interface{}) (interface{}, error) {
		return s.ListBoards(ctx)
	}
}

func MakeCreateBoardEndpoint(s service.Service) endpoint.Endpoint {
	return func(ctx context.Context, request interface{}) (interface{}, error) {
		req := request.(BoardNameRequest)
		return s.CreateBoard(ctx, req.Name)
	}
}

func MakeGetBoardEndpoint(s service.Service) endpoint.Endpoint {
	return func(ctx context.Context, request interface{}) (interface{}, error) {
		req := request.(IDRequest)
		return s.GetBoard(ctx, req.ID)
	}
}

func MakeRenameBoardEndpoint(s service.Service) endpoint.Endpoint {
	return func(ctx context.Context, request interface{}) (interface{}, error) {
		req := request.(BoardNameRequest)
		return s.RenameBoard(ctx, req.ID, req.Name)
	}
}

func MakeDeleteBoardEndpoint(s service.Service) endpoint.Endpoint {
	return func(ctx context.Context, request interface{}) (interface{}, error) {
		req := request.(DeleteBoardRequest)
		return nil, s.DeleteBoard(ctx, req.ID, req.ConfirmName)
	}
}

func MakeEmptyTrashEndpoint(s service.Service) endpoint.Endpoint {
	return func(ctx context.Context, request interface{}) (interface{}, error) {
		req := request.(IDRequest)
		count, err := s.EmptyTrash(ctx, req.ID)
		if err != nil {
			return nil, err
		}
		return EmptyTrashResponse{DeletedCount: count}, nil
	}
}
