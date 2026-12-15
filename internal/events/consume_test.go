package events

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/segmentio/kafka-go"

	"repair/internal/core"
)

type recorder struct {
	event    core.Event
	attempts int
	failOnce bool
}

func (r *recorder) Apply(ctx context.Context, event core.Event) error {
	r.attempts++
	if _, err := event.State(); err != nil {
		return err
	}
	if r.failOnce {
		r.failOnce = false
		return errors.New("база временно недоступна")
	}
	r.event = event
	return nil
}

// проверяем разбор сообщения до передачи сервису
func TestApply(t *testing.T) {
	ctx := context.Background()
	r := &recorder{}
	if err := apply(ctx, r, []byte("bad json")); err == nil {
		t.Fatal("ожидалась ошибка JSON")
	}
	msg := []byte(`{"id":5,"device_id":42,"kind":"repair.opened"}`)
	if err := apply(ctx, r, msg); err != nil {
		t.Fatal(err)
	}
	want := core.Event{ID: 5, DeviceID: 42, Kind: core.Opened}
	if r.event != want {
		t.Fatal(r.event)
	}
}

// после плохих сообщений следующее событие должно дойти до базы
func TestProcess(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	r := &recorder{}
	process(ctx, r, kafka.Message{Value: []byte("bad json")})
	process(ctx, r, kafka.Message{Value: []byte(`{"id":1,"device_id":42,"kind":"unknown"}`)})
	if r.attempts != 1 || ctx.Err() != nil {
		t.Fatal("неверные данные не должны вызывать повторы")
	}

	// первая запись в базу не проходит, вторая должна сработать
	r.attempts = 0
	r.failOnce = true
	msg := kafka.Message{Value: []byte(`{"id":2,"device_id":42,"kind":"repair.completed"}`)}
	process(ctx, r, msg)
	if r.attempts != 2 || r.event.ID != 2 {
		t.Fatal("событие не обработано после сбоя базы")
	}
}
