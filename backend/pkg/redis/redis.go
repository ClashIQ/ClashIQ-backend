package redis

import (
	"context"
	"crypto/tls"
	"fmt"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

type Config struct {
	URL      string
	Host     string
	Port     string
	Password string
	DB       int
	UseTLS   bool
}

// NewClient initializes a Redis client with health-check ping.
func NewClient(ctx context.Context, cfg Config) (*goredis.Client, error) {
	var opts *goredis.Options

	if cfg.URL != "" {
		var err error
		opts, err = goredis.ParseURL(cfg.URL)
		if err != nil {
			return nil, fmt.Errorf("invalid redis url: %w", err)
		}
	} else {
		addr := fmt.Sprintf("%s:%s", cfg.Host, cfg.Port)
		opts = &goredis.Options{
			Addr:     addr,
			Password: cfg.Password,
			DB:       cfg.DB,
		}
	}

	opts.PoolSize = 50
	opts.MinIdleConns = 10
	opts.DialTimeout = 5 * time.Second
	opts.ReadTimeout = 3 * time.Second
	opts.WriteTimeout = 3 * time.Second

	// Enable TLS if explicitly requested or if connecting to Upstash
	if cfg.UseTLS || strings.Contains(opts.Addr, "upstash.io") || strings.HasPrefix(cfg.URL, "rediss://") {
		if opts.TLSConfig == nil {
			opts.TLSConfig = &tls.Config{
				MinVersion: tls.VersionTLS12,
			}
		}
	}

	client := goredis.NewClient(opts)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := client.Ping(pingCtx).Err(); err != nil {
		return nil, fmt.Errorf("redis ping failed: %w", err)
	}

	return client, nil
}

