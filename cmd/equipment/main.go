package main

import (
	"context"
	"log"
	"net"
	"net/http"

	"google.golang.org/grpc"

	"repair/api"
	"repair/internal/events"
	"repair/internal/handlers"
	"repair/internal/services"
	"repair/internal/store"
)

// запускает HTTP, gRPC и чтение событий Kafka
func main() {
	db := store.Open(store.DeviceSchema)
	defer db.Close()
	storage := store.NewDevices(db)
	service := services.NewEquipment(storage)
	s := handlers.NewEquipment(service)

	server := grpc.NewServer()
	api.RegisterEquipmentServer(server, s)
	ln, err := net.Listen("tcp", ":50051")
	if err != nil {
		log.Fatal(err)
	}
	go func() { log.Fatal(server.Serve(ln)) }()
	go events.Consume(context.Background(), service)
	log.Fatal(http.ListenAndServe(":8080", s.Routes()))
}
