package handlers

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"repair/api"
	"repair/internal/core"
	"repair/internal/services"
	"repair/internal/store"
)

func TestDeviceAPI(t *testing.T) {
	db, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	service := services.NewEquipment(store.NewDevices(db))
	s := NewEquipment(service)
	call := func(method, path, body string, code int) {
		t.Helper()
		w := httptest.NewRecorder()
		s.Routes().ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		if w.Code != code {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
	}
	call("GET", "/devices/x", "", 400)
	call("POST", "/devices", "{}", 400)
	call("POST", "/devices", "bad json", 400)
	db.ExpectQuery("INSERT INTO devices").
		WithArgs("Принтер", "204", core.Ready).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).
			AddRow(int64(42)))
	call("POST", "/devices", `{"name":"Принтер","location":"204"}`, 201)
	row := func() *pgxmock.Rows {
		return pgxmock.NewRows([]string{"id", "name", "location", "state"}).
			AddRow(int64(42), "Принтер", "204", core.Ready)
	}
	db.ExpectQuery("SELECT .* WHERE id").WithArgs(int64(42)).WillReturnRows(row())
	call("GET", "/devices/42", "", 200)
	db.ExpectQuery("SELECT .* ORDER BY id").WillReturnRows(row())
	call("GET", "/devices", "", 200)
	ctx := context.Background()
	db.ExpectQuery("SELECT state FROM devices").
		WithArgs(int64(42)).
		WillReturnRows(pgxmock.NewRows([]string{"state"}).
			AddRow(core.Ready))
	reply, err := s.Check(ctx, &api.DeviceID{Id: 42})
	if err != nil || reply.GetState() != core.Ready {
		t.Fatal(reply, err)
	}
	db.ExpectQuery("SELECT state FROM devices").
		WithArgs(int64(99)).WillReturnError(pgx.ErrNoRows)
	if _, err = s.Check(ctx, &api.DeviceID{Id: 99}); status.Code(err) != codes.NotFound {
		t.Fatal(err)
	}
	db.ExpectQuery("SELECT .* WHERE id").WithArgs(int64(99)).WillReturnError(pgx.ErrNoRows)
	call("GET", "/devices/99", "", 404)
	db.ExpectExec("UPDATE devices").
		WithArgs(core.InRepair, int64(1), int64(42)).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	if err := service.Apply(ctx, core.Event{ID: 1, DeviceID: 42, Kind: core.Opened}); err != nil {
		t.Fatal(err)
	}
	if err := db.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
