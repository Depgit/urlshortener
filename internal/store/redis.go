package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/yourusername/urlshortener/internal/models"
)

const cacheTTL = 24 * time.Hour

type RedisStore struct {
	client *redis.Client
}

func NewRedisStore(addr string) *RedisStore {
	client := redis.NewClient(&redis.Options{
		Addr:         addr,
		PoolSize:     20,
		MinIdleConns: 5,
		DialTimeout:  3 * time.Second,
		ReadTimeout:  2 * time.Second,
		WriteTimeout: 2 * time.Second,
	})
	return &RedisStore{client: client}
}

func (r *RedisStore) Set(ctx context.Context, u *models.URL) error {
	data, err := json.Marshal(u)
	if err != nil {
		return fmt.Errorf("marshal url: %w", err)
	}
	return r.client.Set(ctx, cacheKey(u.Code), data, cacheTTL).Err()
}

func (r *RedisStore) Get(ctx context.Context, code string) (*models.URL, error) {
	data, err := r.client.Get(ctx, cacheKey(code)).Bytes()
	if err == redis.Nil {
		return nil, nil // cache miss
	}
	if err != nil {
		return nil, fmt.Errorf("redis get: %w", err)
	}
	var u models.URL
	if err := json.Unmarshal(data, &u); err != nil {
		return nil, fmt.Errorf("unmarshal url: %w", err)
	}
	return &u, nil
}

func (r *RedisStore) Delete(ctx context.Context, code string) error {
	return r.client.Del(ctx, cacheKey(code)).Err()
}

func cacheKey(code string) string {
	return "url:" + code
}
