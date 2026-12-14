package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"time"

	"github.com/segmentio/kafka-go"

	"repair/internal/core"
)

func (s *service) apply(ctx context.Context, data []byte) error {
	var event core.Event
	if err := json.Unmarshal(data, &event); err != nil {
		return err
	}
	state, err := event.State()
	if err != nil {
		return err
	}
	// номер события защищает от повторной доставки после перезапуска
	_, err = s.db.Exec(ctx, "UPDATE devices SET state=$1,last_event=$2 WHERE id=$3 AND last_event<$2", state, event.ID, event.DeviceID)
	return err
}

func (s *service) consume(ctx context.Context) {
	reader := kafka.NewReader(kafka.ReaderConfig{Brokers: []string{os.Getenv("KAFKA_ADDR")}, Topic: "repairs", GroupID: "equipment", MaxWait: time.Second})
	defer reader.Close()
	for ctx.Err() == nil {
		msg, err := reader.FetchMessage(ctx)
		if err != nil {
			log.Print(err)
			time.Sleep(time.Second)
			continue
		}
		for ctx.Err() == nil {
			if err = s.apply(ctx, msg.Value); err == nil {
				break
			}
			log.Print(err)
			time.Sleep(time.Second)
		}
		for ctx.Err() == nil {
			if err = reader.CommitMessages(ctx, msg); err == nil {
				break
			}
			log.Print(err)
			time.Sleep(time.Second)
		}
	}
}
