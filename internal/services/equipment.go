package services

import (
	"context"

	"repair/internal/core"
)

type DeviceStorage interface {
	Create(context.Context, *core.Device) error
	Get(context.Context, int64) (core.Device, error)
	List(context.Context) ([]core.Device, error)
	State(context.Context, int64) (string, error)
	SetState(context.Context, int64, string, int64) error
}

type Equipment struct {
	storage DeviceStorage
}

func NewEquipment(storage DeviceStorage) *Equipment {
	return &Equipment{storage: storage}
}

// проверяем данные устройства перед сохранением
func (s *Equipment) Create(ctx context.Context, d core.Device) (core.Device, error) {
	if err := d.Prepare(); err != nil {
		return d, err
	}
	err := s.storage.Create(ctx, &d)
	return d, err
}

func (s *Equipment) Get(ctx context.Context, id int64) (core.Device, error) {
	return s.storage.Get(ctx, id)
}

func (s *Equipment) List(ctx context.Context) ([]core.Device, error) {
	return s.storage.List(ctx)
}

func (s *Equipment) State(ctx context.Context, id int64) (string, error) {
	return s.storage.State(ctx, id)
}

// определяем состояние по типу события ремонта
func (s *Equipment) Apply(ctx context.Context, event core.Event) error {
	state, err := event.State()
	if err != nil {
		return err
	}
	return s.storage.SetState(ctx, event.DeviceID, state, event.ID)
}
