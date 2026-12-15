package store

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"repair/internal/core"
)

func key(id int64) string { return "repair:" + strconv.FormatInt(id, 10) }

// заполняем кэш под блокировкой строки, чтобы не записать старую версию
func (s *Tickets) Get(ctx context.Context, id int64) (core.Ticket, string, error) {
	data, err := s.cache.Get(ctx, key(id)).Bytes()
	var t core.Ticket
	if err == nil && json.Unmarshal(data, &t) == nil {
		return t, "HIT", nil
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return t, "", err
	}
	defer tx.Rollback(ctx)
	t, err = scanTicket(tx.QueryRow(ctx, "SELECT "+fields+" FROM tickets WHERE id=$1 FOR SHARE", id))
	if err != nil {
		return t, "", missing(err)
	}
	data, err = json.Marshal(t)
	if err != nil {
		return t, "", err
	}
	cacheStatus := "MISS"
	if err = s.cache.Set(ctx, key(id), data, 5*time.Minute).Err(); err != nil {
		cacheStatus = "BYPASS"
	}
	return t, cacheStatus, tx.Commit(ctx)
}
