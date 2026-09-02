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

		CREATE TABLE IF NOT EXISTS click_events (
			id         BIGSERIAL PRIMARY KEY,
			url_id     BIGINT REFERENCES urls(id),
			code       VARCHAR(20) NOT NULL,
			ip         VARCHAR(45),
			country    VARCHAR(100) DEFAULT '',
			city       VARCHAR(100) DEFAULT '',
			device     VARCHAR(20) DEFAULT '',
			browser    VARCHAR(50) DEFAULT '',
			os         VARCHAR(50) DEFAULT '',
			referrer   TEXT DEFAULT '',
			clicked_at TIMESTAMPTZ DEFAULT NOW()
		);
		CREATE INDEX IF NOT EXISTS idx_click_events_code ON click_events(code);
		CREATE INDEX IF NOT EXISTS idx_click_events_clicked_at ON click_events(clicked_at);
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

// RecordClick inserts a click event with geo, device, and referrer metadata.
func (s *PostgresStore) RecordClick(ctx context.Context, event *models.ClickEvent) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO click_events (url_id, code, ip, country, city, device, browser, os, referrer)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		event.URLID, event.Code, event.IP, event.Country, event.City,
		event.Device, event.Browser, event.OS, event.Referrer,
	)
	if err != nil {
		return fmt.Errorf("record click: %w", err)
	}
	return nil
}

// GetClickStats returns aggregated top-5 breakdowns (country, device, browser,
// OS, referrer) for a given short code.
func (s *PostgresStore) GetClickStats(ctx context.Context, code string) (*models.ClickAnalytics, error) {
	analytics := &models.ClickAnalytics{}

	// allowedColumns is a whitelist to prevent SQL injection — only these
	// column names can be interpolated into the query template.
	allowedColumns := map[string]bool{
		"country": true, "device": true, "browser": true, "os": true, "referrer": true,
	}

	queryTopN := func(column string) ([]models.NameCount, error) {
		if !allowedColumns[column] {
			return nil, fmt.Errorf("disallowed column: %s", column)
		}
		rows, err := s.db.QueryContext(ctx,
			fmt.Sprintf(
				`SELECT COALESCE(NULLIF(%s, ''), 'unknown') AS name, COUNT(*) AS cnt
				 FROM click_events WHERE code = $1
				 GROUP BY name ORDER BY cnt DESC LIMIT 5`, column),
			code,
		)
		if err != nil {
			return nil, err
		}
		defer rows.Close()

		var results []models.NameCount
		for rows.Next() {
			var nc models.NameCount
			if err := rows.Scan(&nc.Name, &nc.Count); err != nil {
				return nil, err
			}
			results = append(results, nc)
		}
		return results, rows.Err()
	}

	var err error
	if analytics.TopCountries, err = queryTopN("country"); err != nil {
		return nil, fmt.Errorf("top countries: %w", err)
	}
	if analytics.TopDevices, err = queryTopN("device"); err != nil {
		return nil, fmt.Errorf("top devices: %w", err)
	}
	if analytics.TopBrowsers, err = queryTopN("browser"); err != nil {
		return nil, fmt.Errorf("top browsers: %w", err)
	}
	if analytics.TopOS, err = queryTopN("os"); err != nil {
		return nil, fmt.Errorf("top os: %w", err)
	}
	if analytics.TopReferrers, err = queryTopN("referrer"); err != nil {
		return nil, fmt.Errorf("top referrers: %w", err)
	}

	return analytics, nil
}
