package store

import (
	"context"
	"errors"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"repair/internal/core"
)

type Pool interface {
	Begin(context.Context) (pgx.Tx, error)                           // начинает транзакцию
	Query(context.Context, string, ...any) (pgx.Rows, error)         // возвращает строки запроса
	QueryRow(context.Context, string, ...any) pgx.Row                // получает одну строку
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error) // выполняет SQL-команду без чтения строк
	Close()                                                          // закрывает пул соединений
}

// открываем пул и создаём таблицы сервиса
func Open(schema string) *pgxpool.Pool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	if _, err = db.Exec(ctx, schema); err != nil {
		log.Fatal(err)
	}
	return db
}

func missing(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return core.ErrMissing
	}
	return err
}
