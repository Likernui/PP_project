package store

import (
	"context"

	"github.com/jackc/pgx/v5"

	"repair/internal/core"
)

// добавляем событие в транзакцию заявки
func enqueue(ctx context.Context, tx pgx.Tx, deviceID int64, kind string) error {
	_, err := tx.Exec(
		ctx,
		"INSERT INTO events(device_id,kind) VALUES($1,$2)",
		deviceID, kind,
	)
	return err
}

// берём самое раннее неотправленное событие
func (s *Tickets) NextEvent(ctx context.Context) (core.Event, error) {
	var event core.Event
	err := s.db.QueryRow(ctx, "SELECT id,device_id,kind FROM events ORDER BY id LIMIT 1").Scan(&event.ID, &event.DeviceID, &event.Kind)
	return event, missing(err)
}

func (s *Tickets) DeleteEvent(ctx context.Context, id int64) error {
	_, err := s.db.Exec(ctx, "DELETE FROM events WHERE id=$1", id)
	return err
}
