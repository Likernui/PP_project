package events

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/segmentio/kafka-go"

	"repair/internal/core"
)

type Queue interface {
	NextEvent(context.Context) (core.Event, error)
	DeleteEvent(context.Context, int64) error
}

// удаляем событие из очереди только после подтверждения Kafka
func Publish(ctx context.Context, q Queue) {
	writer := &kafka.Writer{
		Addr:         kafka.TCP(os.Getenv("KAFKA_ADDR")),
		Topic:        "repairs",
		Balancer:     &kafka.Hash{},
		RequiredAcks: kafka.RequireAll,
		BatchTimeout: 10 * time.Millisecond,
	}
	defer writer.Close()
	for ctx.Err() == nil {
		event, err := q.NextEvent(ctx)
		if err == nil {
			data, errJSON := json.Marshal(event)
			if errJSON != nil {
				log.Fatal(errJSON)
			}
			err = writer.WriteMessages(ctx, kafka.Message{
				Key:   []byte(strconv.FormatInt(event.DeviceID, 10)),
				Value: data,
			})
			if err == nil {
				err = q.DeleteEvent(ctx, event.ID)
			}
		}
		if err != nil {
			if !errors.Is(err, core.ErrMissing) {
				log.Print(err)
			}
			time.Sleep(500 * time.Millisecond)
		}
	}
}
