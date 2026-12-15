package events

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"time"

	"github.com/segmentio/kafka-go"

	"repair/internal/core"
)

type Processor interface {
	Apply(context.Context, core.Event) error
}

// разбираем JSON и передаём событие сервису
func apply(ctx context.Context, s Processor, data []byte) error {
	var event core.Event
	if err := json.Unmarshal(data, &event); err != nil {
		return core.ErrInput
	}
	return s.Apply(ctx, event)
}

// пропускаем неверные данные, при сбое базы повторяем попытку
func process(ctx context.Context, s Processor, msg kafka.Message) {
	for ctx.Err() == nil {
		err := apply(ctx, s, msg.Value)
		if err == nil {
			return
		}
		if errors.Is(err, core.ErrInput) {
			log.Printf("пропускаем некорректное событие Kafka: partition=%d offset=%d", msg.Partition, msg.Offset)
			return
		}
		log.Print(err)
		time.Sleep(time.Second)
	}
}

// читаем события ремонта и подтверждаем их после обработки
func Consume(ctx context.Context, s Processor) {
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers: []string{os.Getenv("KAFKA_ADDR")},
		Topic:   "repairs",
		GroupID: "equipment",
		MaxWait: time.Second,
	})
	defer reader.Close()
	for ctx.Err() == nil {
		msg, err := reader.FetchMessage(ctx)
		if err != nil {
			log.Print(err)
			time.Sleep(time.Second)
			continue
		}

		process(ctx, s, msg)

		for ctx.Err() == nil {
			if err = reader.CommitMessages(ctx, msg); err == nil {
				break
			}
			log.Print(err)
			time.Sleep(time.Second)
		}
	}
}
