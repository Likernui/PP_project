package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"

	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"repair/api"
	"repair/internal/core"
	"repair/internal/store"
	"repair/internal/web"
)

const schema = `CREATE TABLE IF NOT EXISTS devices (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 name text NOT NULL, location text NOT NULL,
 state text NOT NULL CHECK(state IN ('ready','in_repair','retired')),
 last_event bigint NOT NULL DEFAULT 0)`

type service struct {
	api.UnimplementedEquipmentServer
	db store.Pool
}

func (s *service) Check(ctx context.Context, req *api.DeviceID) (*api.DeviceState, error) {
	var state string
	err := s.db.QueryRow(ctx, "SELECT state FROM devices WHERE id=$1", req.Id).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, status.Error(codes.NotFound, "устройство не найдено")
	}
	if err != nil {
		log.Print(err)
		return nil, status.Error(codes.Unavailable, "ошибка базы оборудования")
	}
	return &api.DeviceState{State: state}, nil
}

func (s *service) create(w http.ResponseWriter, r *http.Request) (any, error) {
	var d core.Device
	if err := web.Body(w, r, &d); err != nil {
		return nil, err
	}
	if err := d.Prepare(); err != nil {
		return nil, err
	}
	err := s.db.QueryRow(r.Context(), "INSERT INTO devices(name,location,state) VALUES ($1,$2,$3) RETURNING id", d.Name, d.Location, d.State).Scan(&d.ID)
	return d, err
}

func (s *service) get(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := web.ID(r)
	if err != nil {
		return nil, err
	}
	var d core.Device
	err = s.db.QueryRow(r.Context(), "SELECT id,name,location,state FROM devices WHERE id=$1", id).Scan(&d.ID, &d.Name, &d.Location, &d.State)
	return d, err
}

func (s *service) list(w http.ResponseWriter, r *http.Request) (any, error) {
	rows, err := s.db.Query(r.Context(), "SELECT id,name,location,state FROM devices ORDER BY id")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[core.Device])
}

func main() {
	s := &service{db: store.Open(schema)}
	defer s.db.Close()
	server := grpc.NewServer()
	api.RegisterEquipmentServer(server, s)
	ln, err := net.Listen("tcp", ":50051")
	if err != nil {
		log.Fatal(err)
	}
	go func() { log.Fatal(server.Serve(ln)) }()
	go s.consume(context.Background())
	log.Fatal(http.ListenAndServe(":8080", s.routes()))
}

func (s *service) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /devices", web.JSON(201, s.create))
	mux.HandleFunc("GET /devices", web.JSON(200, s.list))
	mux.HandleFunc("GET /devices/{id}", web.JSON(200, s.get))
	return mux
}
