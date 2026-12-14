package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/segmentio/kafka-go"

	"repair/internal/core"
)

func enqueue(ctx context.Context, tx pgx.Tx, deviceID int64, kind string) error {
	_, err := tx.Exec(ctx, "INSERT INTO events(device_id,kind) VALUES($1,$2)", deviceID, kind)
	return err
}

func (s *service) publish(ctx context.Context) {
	writer := &kafka.Writer{Addr: kafka.TCP(os.Getenv("KAFKA_ADDR")), Topic: "repairs", Balancer: &kafka.Hash{}, RequiredAcks: kafka.RequireAll, BatchTimeout: 10 * time.Millisecond}
	defer writer.Close()
	for ctx.Err() == nil {
		var event core.Event
		err := s.db.QueryRow(ctx, "SELECT id,device_id,kind FROM events ORDER BY id LIMIT 1").Scan(&event.ID, &event.DeviceID, &event.Kind)
		if err == nil {
			data, errJSON := json.Marshal(event)
			if errJSON != nil {
				log.Fatal(errJSON)
			}
			err = writer.WriteMessages(ctx, kafka.Message{Key: []byte(strconv.FormatInt(event.DeviceID, 10)), Value: data})
			if err == nil {
				_, err = s.db.Exec(ctx, "DELETE FROM events WHERE id=$1", event.ID)
			}
		}
		if err != nil {
			if !errors.Is(err, pgx.ErrNoRows) {
				log.Print(err)
			}
			time.Sleep(500 * time.Millisecond)
		}
	}
}
