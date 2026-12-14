package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"repair/api"
	"repair/internal/core"
	"repair/internal/store"
	"repair/internal/web"
)

const schema = `CREATE TABLE IF NOT EXISTS tickets (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 device_id bigint NOT NULL, description text NOT NULL,
 status text NOT NULL CHECK(status IN ('open','in_progress','completed')), result text NOT NULL DEFAULT '');
 CREATE UNIQUE INDEX IF NOT EXISTS one_active ON tickets(device_id) WHERE status <> 'completed';
 CREATE TABLE IF NOT EXISTS events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, device_id bigint NOT NULL, kind text NOT NULL)`
const fields = "id,device_id,description,status,result"

type service struct {
	db      store.Pool
	cache   *redis.Client
	devices api.EquipmentClient
}

func (s *service) create(w http.ResponseWriter, r *http.Request) (any, error) {
	var input struct {
		DeviceID    int64  `json:"device_id"`
		Description string `json:"description"`
	}
	if err := web.Body(w, r, &input); err != nil {
		return nil, err
	}
	t := core.Ticket{DeviceID: input.DeviceID, Description: input.Description}
	if err := t.Prepare(); err != nil {
		return nil, err
	}
	ctx := r.Context()
	check, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	device, err := s.devices.Check(check, &api.DeviceID{Id: t.DeviceID})
	if status.Code(err) == codes.NotFound {
		return nil, core.ErrMissing
	}
	if err != nil {
		log.Print(err)
		return nil, core.ErrUnavailable
	}
	if err := core.CheckState(device.State); err != nil {
		return nil, err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	err = tx.QueryRow(ctx, "INSERT INTO tickets(device_id,description,status) VALUES($1,$2,$3) RETURNING id", t.DeviceID, t.Description, t.Status).Scan(&t.ID)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return nil, core.ErrConflict
	}
	if err != nil {
		return nil, err
	}
	if err := enqueue(ctx, tx, t.DeviceID, core.Opened); err != nil {
		return nil, err
	}
	return t, tx.Commit(ctx)
}

func (s *service) update(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := web.ID(r)
	if err != nil {
		return nil, err
	}
	var input struct {
		Status string `json:"status"`
		Result string `json:"result"`
	}
	if err := web.Body(w, r, &input); err != nil {
		return nil, err
	}
	ctx := r.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	t, err := scanTicket(tx.QueryRow(ctx, "SELECT "+fields+" FROM tickets WHERE id=$1 FOR UPDATE", id))
	if err != nil {
		return nil, err
	}
	event, err := t.Advance(input.Status, input.Result)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, "UPDATE tickets SET status=$1,result=$2 WHERE id=$3", t.Status, t.Result, id); err != nil {
		return nil, err
	}
	if event != "" {
		if err := enqueue(ctx, tx, t.DeviceID, event); err != nil {
			return nil, err
		}
	}
	// блокировка строки сохраняется до удаления старой копии
	if err := s.cache.Del(ctx, key(id)).Err(); err != nil {
		log.Print(err)
		return nil, core.ErrUnavailable
	}
	return t, tx.Commit(ctx)
}

func (s *service) list(w http.ResponseWriter, r *http.Request) (any, error) {
	rows, err := s.db.Query(r.Context(), "SELECT "+fields+" FROM tickets ORDER BY id")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[core.Ticket])
}

func main() {
	conn, err := grpc.NewClient(os.Getenv("EQUIPMENT_ADDR"), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()
	s := &service{db: store.Open(schema), cache: redis.NewClient(&redis.Options{Addr: os.Getenv("REDIS_ADDR")}), devices: api.NewEquipmentClient(conn)}
	defer s.db.Close()
	go s.publish(context.Background())
	log.Fatal(http.ListenAndServe(":8080", s.routes()))
}

func (s *service) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /repairs", web.JSON(201, s.create))
	mux.HandleFunc("GET /repairs", web.JSON(200, s.list))
	mux.HandleFunc("GET /repairs/{id}", web.JSON(200, s.get))
	mux.HandleFunc("PATCH /repairs/{id}", web.JSON(200, s.update))
	return mux
}
