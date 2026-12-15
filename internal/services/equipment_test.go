package services

import (
	"context"
	"testing"

	"repair/internal/core"
)

// вместо PostgreSQL запоминаем устройство в памяти
type fakeDevices struct {
	DeviceStorage
	saved core.Device
}

func (f *fakeDevices) Create(ctx context.Context, d *core.Device) error {
	d.ID = 42
	f.saved = *d
	return nil
}

func TestCreateDevice(t *testing.T) {
	storage := &fakeDevices{}
	s := NewEquipment(storage)
	ctx := context.Background()
	if _, err := s.Create(ctx, core.Device{}); err != core.ErrInput || storage.saved.ID != 0 {
		t.Fatal("неверное устройство не должно попасть в хранилище")
	}
	d, err := s.Create(ctx, core.Device{Name: " Принтер ", Location: "204"})
	if err != nil || d.ID != 42 || storage.saved.Name != "Принтер" || storage.saved.State != core.Ready {
		t.Fatal(d, err)
	}
}
