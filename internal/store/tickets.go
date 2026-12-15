package store

import (
	"context"
	"errors"
	"log"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/redis/go-redis/v9"

	"repair/internal/core"
)

const TicketSchema = `CREATE TABLE IF NOT EXISTS tickets (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 device_id bigint NOT NULL, description text NOT NULL,
 status text NOT NULL CHECK(status IN ('open','in_progress','completed')), result text NOT NULL DEFAULT '');
 CREATE UNIQUE INDEX IF NOT EXISTS one_active ON tickets(device_id) WHERE status <> 'completed';
 CREATE TABLE IF NOT EXISTS events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, device_id bigint NOT NULL, kind text NOT NULL)`
const fields = "id,device_id,description,status,result"

type Tickets struct {
	db    Pool
	cache *redis.Client
}

func NewTickets(db Pool, cache *redis.Client) *Tickets {
	return &Tickets{db: db, cache: cache}
}

func scanTicket(row pgx.Row) (core.Ticket, error) {
	var t core.Ticket
	err := row.Scan(&t.ID, &t.DeviceID, &t.Description, &t.Status, &t.Result)
	return t, err
}

// сохраняем заявку и событие в одной транзакции
func (s *Tickets) Create(ctx context.Context, t *core.Ticket) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	err = tx.QueryRow(
		ctx,
		"INSERT INTO tickets(device_id,description,status) VALUES($1,$2,$3) RETURNING id",
		t.DeviceID, t.Description, t.Status,
	).Scan(&t.ID)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return core.ErrConflict
	}
	if err != nil {
		return err
	}
	if err := enqueue(ctx, tx, t.DeviceID, core.Opened); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// блокируем заявку до сохранения изменений и удаления кэша
func (s *Tickets) Update(ctx context.Context, id int64, status, result string) (core.Ticket, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return core.Ticket{}, err
	}
	defer tx.Rollback(ctx)
	t, err := scanTicket(tx.QueryRow(ctx, "SELECT "+fields+" FROM tickets WHERE id=$1 FOR UPDATE", id))
	if err != nil {
		return core.Ticket{}, missing(err)
	}
	event, err := t.Advance(status, result)
	if err != nil {
		return core.Ticket{}, err
	}
	if _, err := tx.Exec(
		ctx,
		"UPDATE tickets SET status=$1,result=$2 WHERE id=$3",
		t.Status, t.Result, id,
	); err != nil {
		return core.Ticket{}, err
	}
	if event != "" {
		if err := enqueue(ctx, tx, t.DeviceID, event); err != nil {
			return core.Ticket{}, err
		}
	}
	// блокировка строки сохраняется до удаления старой копии
	if err := s.cache.Del(ctx, key(id)).Err(); err != nil {
		log.Print(err)
		return core.Ticket{}, core.ErrUnavailable
	}
	return t, tx.Commit(ctx)
}

func (s *Tickets) List(ctx context.Context) ([]core.Ticket, error) {
	rows, err := s.db.Query(ctx, "SELECT "+fields+" FROM tickets ORDER BY id")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[core.Ticket])
}
