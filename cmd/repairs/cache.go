package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"repair/internal/core"
	"repair/internal/web"
)

func key(id int64) string { return "repair:" + strconv.FormatInt(id, 10) }
func scanTicket(row pgx.Row) (core.Ticket, error) {
	var t core.Ticket
	err := row.Scan(&t.ID, &t.DeviceID, &t.Description, &t.Status, &t.Result)
	return t, err
}

func (s *service) get(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := web.ID(r)
	if err != nil {
		return nil, err
	}
	ctx := r.Context()
	data, err := s.cache.Get(ctx, key(id)).Bytes()
	var t core.Ticket
	if err == nil && json.Unmarshal(data, &t) == nil {
		w.Header().Set("X-Cache", "HIT")
		return t, nil
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	// параллельное изменение дождётся заполнения кэша и удалит эту версию
	t, err = scanTicket(tx.QueryRow(ctx, "SELECT "+fields+" FROM tickets WHERE id=$1 FOR SHARE", id))
	if err != nil {
		return nil, err
	}
	data, err = json.Marshal(t)
	if err != nil {
		return nil, err
	}
	if err = s.cache.Set(ctx, key(id), data, 5*time.Minute).Err(); err != nil {
		w.Header().Set("X-Cache", "BYPASS")
	} else {
		w.Header().Set("X-Cache", "MISS")
	}
	return t, tx.Commit(ctx)
}
