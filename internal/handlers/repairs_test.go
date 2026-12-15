package handlers

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/pashagolub/pgxmock/v4"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"repair/api"
	"repair/internal/core"
	"repair/internal/services"
	"repair/internal/store"
)

type deviceReply struct {
	state string
	err   error
}

func (d deviceReply) Check(context.Context, *api.DeviceID, ...grpc.CallOption) (*api.DeviceState, error) {
	return &api.DeviceState{State: d.state}, d.err
}

func call(t *testing.T, s *Repairs, method, path, body string, code int) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	s.Routes().ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	if w.Code != code {
		t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
	}
	return w
}

func TestCreate(t *testing.T) {
	db, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	storage := store.NewTickets(db, nil)

	const body = `{"device_id":42,"description":"нет печати"}`
	for _, tc := range []struct {
		reply deviceReply
		code  int
	}{
		{deviceReply{err: status.Error(codes.NotFound, "нет")}, 404},
		{deviceReply{err: status.Error(codes.Unavailable, "нет связи")}, 503},
		{deviceReply{state: core.Retired}, 409},
	} {
		s := NewRepairs(services.NewRepairs(storage, tc.reply))
		call(t, s, "POST", "/repairs", body, tc.code)
	}
	s := NewRepairs(services.NewRepairs(storage, deviceReply{state: core.Ready}))
	call(t, s, "POST", "/repairs", "{}", 400)
	call(t, s, "POST", "/repairs", "{}{}", 400)
	db.ExpectBegin()
	db.ExpectQuery("INSERT INTO tickets").
		WithArgs(int64(42), "нет печати", core.Open).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).
			AddRow(int64(7)))
	db.ExpectExec("INSERT INTO events").
		WithArgs(int64(42), core.Opened).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	db.ExpectCommit()
	call(t, s, "POST", "/repairs", body, 201)
	if err := db.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCacheAndUpdate(t *testing.T) {
	db, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cache := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	defer cache.Close()
	s := NewRepairs(services.NewRepairs(store.NewTickets(db, cache), nil))
	row := func(state string) *pgxmock.Rows {
		return pgxmock.NewRows([]string{"id", "device_id", "description", "status", "result"}).
			AddRow(int64(7), int64(42), "нет печати", state, "")
	}
	db.ExpectBegin()
	db.ExpectQuery("SELECT .* FOR SHARE").WithArgs(int64(7)).WillReturnRows(row(core.Working))
	db.ExpectCommit()
	for _, want := range []string{"MISS", "HIT"} {
		w := call(t, s, "GET", "/repairs/7", "", 200)
		if w.Header().Get("X-Cache") != want {
			t.Fatal(w.Header())
		}
	}
	db.ExpectBegin()
	db.ExpectQuery("SELECT .* FOR UPDATE").WithArgs(int64(7)).WillReturnRows(row(core.Working))
	db.ExpectExec("UPDATE tickets").
		WithArgs(core.Done, "починен", int64(7)).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	db.ExpectExec("INSERT INTO events").
		WithArgs(int64(42), core.Completed).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	db.ExpectCommit()
	call(t, s, "PATCH", "/repairs/7", `{"status":"completed","result":"починен"}`, 200)
	if n, err := cache.Exists(context.Background(), "repair:7").Result(); err != nil || n != 0 {
		t.Fatalf("старый ключ: %d %v", n, err)
	}
	db.ExpectQuery("SELECT .* ORDER BY id").WillReturnRows(row(core.Done))
	call(t, s, "GET", "/repairs", "", 200)
	if err := db.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
