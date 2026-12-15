package store

import (
	"context"

	"github.com/jackc/pgx/v5"

	"repair/internal/core"
)

const DeviceSchema = `CREATE TABLE IF NOT EXISTS devices (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 name text NOT NULL, location text NOT NULL,
 state text NOT NULL CHECK(state IN ('ready','in_repair','retired')),
 last_event bigint NOT NULL DEFAULT 0)`

type Devices struct {
	db Pool
}

func NewDevices(db Pool) *Devices { return &Devices{db: db} }

// читаем только состояние для проверки по gRPC
func (s *Devices) State(ctx context.Context, id int64) (string, error) {
	var state string
	err := s.db.QueryRow(ctx, "SELECT state FROM devices WHERE id=$1", id).Scan(&state)
	return state, missing(err)
}

// записываем выданный базой ID в карточку устройства
func (s *Devices) Create(ctx context.Context, d *core.Device) error {
	return s.db.QueryRow(
		ctx,
		"INSERT INTO devices(name,location,state) VALUES ($1,$2,$3) RETURNING id",
		d.Name, d.Location, d.State,
	).Scan(&d.ID)
}

func (s *Devices) Get(ctx context.Context, id int64) (core.Device, error) {
	var d core.Device
	err := s.db.QueryRow(
		ctx,
		"SELECT id,name,location,state FROM devices WHERE id=$1",
		id,
	).Scan(&d.ID, &d.Name, &d.Location, &d.State)
	return d, missing(err)
}

func (s *Devices) List(ctx context.Context) ([]core.Device, error) {
	rows, err := s.db.Query(ctx, "SELECT id,name,location,state FROM devices ORDER BY id")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[core.Device])
}

func (s *Devices) SetState(ctx context.Context, id int64, state string, eventID int64) error {
	// пропускаем старые и повторные события
	_, err := s.db.Exec(
		ctx,
		"UPDATE devices SET state=$1,last_event=$2 WHERE id=$3 AND last_event<$2",
		state, eventID, id,
	)
	return err
}
