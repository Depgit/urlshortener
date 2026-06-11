package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "github.com/lib/pq"

	"github.com/yourusername/urlshortener/internal/models"
)

type PostgresStore struct {
	db *sql.DB
}

func NewPostgresStore(connURL string) (*PostgresStore, error) {
	db, err := sql.Open("postgres", connURL)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(5 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("ping db: %w", err)
	}

	return &PostgresStore{db: db}, nil
}

func (s *PostgresStore) Close() error {
	return s.db.Close()
}

func (s *PostgresStore) Migrate() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS urls (
			id          BIGSERIAL PRIMARY KEY,
			code        VARCHAR(20) UNIQUE NOT NULL,
			original_url TEXT NOT NULL,
			clicks      BIGINT DEFAULT 0,
			created_at  TIMESTAMPTZ DEFAULT NOW()
		);
		CREATE INDEX IF NOT EXISTS idx_urls_code ON urls(code);
	`)
	return err
}

func (s *PostgresStore) Save(ctx context.Context, code, originalURL string) (*models.URL, error) {
	u := &models.URL{}
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO urls (code, original_url) VALUES ($1, $2)
		 RETURNING id, code, original_url, clicks, created_at`,
		code, originalURL,
	).Scan(&u.ID, &u.Code, &u.OriginalURL, &u.Clicks, &u.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("save url: %w", err)
	}
	return u, nil
}

func (s *PostgresStore) GetByCode(ctx context.Context, code string) (*models.URL, error) {
	u := &models.URL{}
	err := s.db.QueryRowContext(ctx,
		`SELECT id, code, original_url, clicks, created_at FROM urls WHERE code = $1`,
		code,
	).Scan(&u.ID, &u.Code, &u.OriginalURL, &u.Clicks, &u.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get url: %w", err)
	}
	return u, nil
}

func (s *PostgresStore) IncrementClicks(ctx context.Context, code string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE urls SET clicks = clicks + 1 WHERE code = $1`, code,
	)
	return err
}

func (s *PostgresStore) CodeExists(ctx context.Context, code string) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM urls WHERE code = $1)`, code,
	).Scan(&exists)
	return exists, err
}
