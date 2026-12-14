package web

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"

	"repair/internal/core"
)

func Body(w http.ResponseWriter, r *http.Request, v any) error {
	// ограничиваем чтение тела запроса до 64 КиБ
	const maxBodyBytes = 64 * 1024
	body := http.MaxBytesReader(w, r.Body, maxBodyBytes)

	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields() // отклоняем неизвестные поля JSON

	// читаем первый JSON-объект и заполняем структуру по адресу v
	if err := dec.Decode(v); err != nil {
		return core.ErrInput
	}

	// после первого объекта ожидаем конец запроса (io.EOF)
	if dec.Decode(new(any)) != io.EOF {
		return core.ErrInput
	}
	return nil
}

func ID(r *http.Request) (int64, error) {
	// читаем номер из адреса
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	// нужен положительный номер
	if err != nil || id <= 0 {
		return 0, core.ErrInput
	}
	return id, nil
}

// функция для JSON, принимает w и r, возвращает данные и ошибку
type Handler func(http.ResponseWriter, *http.Request) (any, error)

func JSON(code int, h Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// вызываем переданную функцию, например s.create
		data, err := h(w, r)
		status := code

		// при ошибке выбираем подходящий HTTP-код
		if err != nil {
			switch {
			case errors.Is(err, core.ErrInput):
				status = 400
			case errors.Is(err, core.ErrMissing), errors.Is(err, pgx.ErrNoRows):
				status = 404
				err = core.ErrMissing
			case errors.Is(err, core.ErrConflict):
				status = 409
			case errors.Is(err, core.ErrUnavailable):
				status = 503
			default:
				log.Print(err)
				status = 500
				err = errors.New("внутренняя ошибка")
			}
			data = map[string]string{"error": err.Error()}
		}

		// отправляем HTTP-код и ответ в JSON
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(data)
	}
}
