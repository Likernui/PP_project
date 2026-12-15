package handlers

import (
	"context"
	"net/http"

	"repair/internal/core"
	"repair/internal/web"
)

type ticketService interface {
	Create(context.Context, core.Ticket) (core.Ticket, error)
	Get(context.Context, int64) (core.Ticket, string, error)
	List(context.Context) ([]core.Ticket, error)
	Update(context.Context, int64, string, string) (core.Ticket, error)
}

type Repairs struct {
	service ticketService
}

func NewRepairs(service ticketService) *Repairs {
	return &Repairs{service: service}
}

// принимаем описание поломки и номер устройства
func (s *Repairs) create(w http.ResponseWriter, r *http.Request) (any, error) {
	var input struct {
		DeviceID    int64  `json:"device_id"`
		Description string `json:"description"`
	}
	if err := web.Body(w, r, &input); err != nil {
		return nil, err
	}
	t := core.Ticket{DeviceID: input.DeviceID, Description: input.Description}
	return s.service.Create(r.Context(), t)
}

// передаём новый статус и результат ремонта
func (s *Repairs) update(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := web.ID(r)
	if err != nil {
		return nil, err
	}
	var input struct {
		Status string `json:"status"`
		Result string `json:"result"`
	}
	if err := web.Body(w, r, &input); err != nil {
		return nil, err
	}
	return s.service.Update(r.Context(), id, input.Status, input.Result)
}

// возвращаем заявку и признак попадания в кэш
func (s *Repairs) get(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := web.ID(r)
	if err != nil {
		return nil, err
	}

	t, cache, err := s.service.Get(r.Context(), id)
	if cache != "" {
		w.Header().Set("X-Cache", cache)
	}
	return t, err
}

// возвращаем список заявок
func (s *Repairs) list(w http.ResponseWriter, r *http.Request) (any, error) {
	return s.service.List(r.Context())
}

// связываем маршруты с обработчиками заявок
func (s *Repairs) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /repairs", web.JSON(201, s.create))
	mux.HandleFunc("GET /repairs", web.JSON(200, s.list))
	mux.HandleFunc("GET /repairs/{id}", web.JSON(200, s.get))
	mux.HandleFunc("PATCH /repairs/{id}", web.JSON(200, s.update))
	return mux
}
