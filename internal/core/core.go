package core

import (
	"errors"
	"strings"
)

var (
	ErrInput       = errors.New("проверьте обязательные поля и допустимые значения")
	ErrMissing     = errors.New("запись не найдена")
	ErrConflict    = errors.New("текущее состояние не допускает операцию")
	ErrUnavailable = errors.New("зависимый сервис недоступен")
)

const (
	Ready     = "ready"
	Retired   = "retired"
	InRepair  = "in_repair"
	Open      = "open"
	Working   = "in_progress"
	Done      = "completed"
	Opened    = "repair.opened"
	Completed = "repair.completed"
)

type Device struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Location string `json:"location"`
	State    string `json:"state"`
}

func (d *Device) Prepare() error {
	d.Name = strings.TrimSpace(d.Name)
	d.Location = strings.TrimSpace(d.Location)
	if d.State == "" {
		d.State = Ready
	}
	if d.Name == "" || d.Location == "" || (d.State != Ready && d.State != Retired) {
		return ErrInput
	}
	return nil
}

type Ticket struct {
	ID          int64  `json:"id"`
	DeviceID    int64  `json:"device_id"`
	Description string `json:"description"`
	Status      string `json:"status"`
	Result      string `json:"result"`
}

func (t *Ticket) Prepare() error {
	t.Description = strings.TrimSpace(t.Description)
	if t.DeviceID <= 0 || t.Description == "" {
		return ErrInput
	}
	t.Status = Open
	t.Result = ""
	return nil
}

func CheckState(state string) error {
	if state != Ready {
		return ErrConflict
	}
	return nil
}

func (t *Ticket) Advance(next, result string) (string, error) {
	result = strings.TrimSpace(result)
	switch next {
	case Working:
		if result != "" {
			return "", ErrInput
		}
		if t.Status != Open {
			return "", ErrConflict
		}
		t.Status = Working
		return "", nil
	case Done:
		if result == "" {
			return "", ErrInput
		}
		if t.Status != Working {
			return "", ErrConflict
		}
		t.Status, t.Result = Done, result
		return Completed, nil
	default:
		return "", ErrInput
	}
}

type Event struct {
	ID       int64  `json:"id"`
	DeviceID int64  `json:"device_id"`
	Kind     string `json:"kind"`
}

func (e Event) State() (string, error) {
	if e.ID <= 0 || e.DeviceID <= 0 {
		return "", ErrInput
	}
	switch e.Kind {
	case Opened:
		return InRepair, nil
	case Completed:
		return Ready, nil
	default:
		return "", ErrInput
	}
}
