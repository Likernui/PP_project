package handlers

import (
	"context"
	"errors"
	"log"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"repair/api"
	"repair/internal/core"
	"repair/internal/web"
)

type deviceService interface {
	Create(context.Context, core.Device) (core.Device, error)
	Get(context.Context, int64) (core.Device, error)
	List(context.Context) ([]core.Device, error)
	State(context.Context, int64) (string, error)
}

type Equipment struct {
	api.UnimplementedEquipmentServer // из device_grpc.pb.go (возвращает ошибку для нереализованных методов)
	service                          deviceService
}

func NewEquipment(service deviceService) *Equipment {
	return &Equipment{service: service}
}

// возвращает состояние устройства по gRPC
func (s *Equipment) Check(ctx context.Context, req *api.DeviceID) (*api.DeviceState, error) {
	state, err := s.service.State(ctx, req.Id)
	if errors.Is(err, core.ErrMissing) {
		return nil, status.Error(codes.NotFound, "устройство не найдено")
	}
	if err != nil {
		log.Print(err)
		return nil, status.Error(codes.Unavailable, "ошибка базы оборудования")
	}
	return &api.DeviceState{State: state}, nil
}

// добавляет устройство в базу
func (s *Equipment) create(w http.ResponseWriter, r *http.Request) (any, error) {
	var d core.Device
	if err := web.Body(w, r, &d); err != nil {
		return nil, err
	}
	return s.service.Create(r.Context(), d)
}

// возвращает устройство по ID
func (s *Equipment) get(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := web.ID(r)
	if err != nil {
		return nil, err
	}
	return s.service.Get(r.Context(), id)
}

// возвращает список устройств
func (s *Equipment) list(w http.ResponseWriter, r *http.Request) (any, error) {
	return s.service.List(r.Context())
}

// связывает HTTP-маршруты с обработчиками
func (s *Equipment) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /devices", web.JSON(201, s.create))
	mux.HandleFunc("GET /devices", web.JSON(200, s.list))
	mux.HandleFunc("GET /devices/{id}", web.JSON(200, s.get))
	return mux
}
