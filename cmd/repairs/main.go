package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"repair/api"
	"repair/internal/events"
	"repair/internal/handlers"
	"repair/internal/services"
	"repair/internal/store"
)

// запускаем API заявок и отправку событий в Kafka
func main() {
	conn, err := grpc.NewClient(
		os.Getenv("EQUIPMENT_ADDR"),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()

	db := store.Open(store.TicketSchema)
	defer db.Close()
	cache := redis.NewClient(&redis.Options{Addr: os.Getenv("REDIS_ADDR")})
	defer cache.Close()

	storage := store.NewTickets(db, cache)
	service := services.NewRepairs(storage, api.NewEquipmentClient(conn))
	s := handlers.NewRepairs(service)
	go events.Publish(context.Background(), storage)
	log.Fatal(http.ListenAndServe(":8080", s.Routes()))
}
