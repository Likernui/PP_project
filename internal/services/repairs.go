package services

import (
	"context"
	"log"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"repair/api"
	"repair/internal/core"
)

type TicketStorage interface {
	Create(context.Context, *core.Ticket) error
	Get(context.Context, int64) (core.Ticket, string, error)
	List(context.Context) ([]core.Ticket, error)
	Update(context.Context, int64, string, string) (core.Ticket, error)
}

type Repairs struct {
	storage TicketStorage
	devices api.EquipmentClient
}

func NewRepairs(storage TicketStorage, devices api.EquipmentClient) *Repairs {
	return &Repairs{storage: storage, devices: devices}
}

// ждём ответа оборудования до сохранения заявки
func (s *Repairs) Create(ctx context.Context, t core.Ticket) (core.Ticket, error) {
	if err := t.Prepare(); err != nil {
		return t, err
	}

	check, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	device, err := s.devices.Check(check, &api.DeviceID{Id: t.DeviceID})
	if status.Code(err) == codes.NotFound {
		return t, core.ErrMissing
	}
	if err != nil {
		log.Print(err)
		return t, core.ErrUnavailable
	}
	if err := core.CheckState(device.State); err != nil {
		return t, err
	}

	err = s.storage.Create(ctx, &t)
	return t, err
}

func (s *Repairs) Get(ctx context.Context, id int64) (core.Ticket, string, error) {
	return s.storage.Get(ctx, id)
}

func (s *Repairs) List(ctx context.Context) ([]core.Ticket, error) {
	return s.storage.List(ctx)
}

// проверка перехода выполняется под блокировкой заявки
func (s *Repairs) Update(ctx context.Context, id int64, status, result string) (core.Ticket, error) {
	return s.storage.Update(ctx, id, status, result)
}
