package cache

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

type Store interface {
	AllowRate(ctx context.Context, key string, limit int, window time.Duration) (bool, int, time.Duration, error)
	Ping(ctx context.Context) error
	Close() error
}

const numShards = 64

type bucket struct {
	count int
	exp   int64
}

type shard struct {
	mu    sync.Mutex
	rates map[string]bucket
	_     [48]byte // cache-line padding to prevent false sharing
}

// MemoryStore is a 64-shard, lock-partitioned TTL rate limiter.
type MemoryStore struct {
	maxPerShard int
	shards      [numShards]shard
}

func NewMemory(maxSize int) *MemoryStore {
	if maxSize <= 0 {
		maxSize = 32768
	}
	per := maxSize / numShards
	if per < 64 {
		per = 64
	}
	m := &MemoryStore{maxPerShard: per}
	for i := range m.shards {
		m.shards[i].rates = make(map[string]bucket)
	}
	return m
}

func shardIndex(key string) uint64 {
	var h uint64 = 14695981039346656037
	for i := 0; i < len(key); i++ {
		h ^= uint64(key[i])
		h *= 1099511628211
	}
	return h & (numShards - 1)
}

func (m *MemoryStore) AllowRate(_ context.Context, key string, limit int, window time.Duration) (bool, int, time.Duration, error) {
	if limit <= 0 || window <= 0 {
		return true, 0, 0, nil
	}
	now := time.Now().UnixNano()
	winNS := window.Nanoseconds()
	s := &m.shards[shardIndex(key)]

	s.mu.Lock()
	if len(s.rates) >= m.maxPerShard {
		for k, b := range s.rates {
			if now >= b.exp {
				delete(s.rates, k)
			}
		}
		if len(s.rates) >= m.maxPerShard {
			evict := len(s.rates) / 2
			for k := range s.rates {
				delete(s.rates, k)
				evict--
				if evict <= 0 {
					break
				}
			}
		}
	}
	b, ok := s.rates[key]
	if !ok || now >= b.exp {
		s.rates[key] = bucket{count: 1, exp: now + winNS}
		s.mu.Unlock()
		return true, limit - 1, 0, nil
	}
	if b.count >= limit {
		rem := time.Duration(b.exp - now)
		s.mu.Unlock()
		return false, 0, rem, nil
	}
	b.count++
	s.rates[key] = b
	left := limit - b.count
	s.mu.Unlock()
	return true, left, 0, nil
}

func (m *MemoryStore) Ping(context.Context) error { return nil }
func (m *MemoryStore) Close() error               { return nil }

type RedisStore struct {
	client *redis.Client
}

var rateScript = redis.NewScript(`
local current = redis.call("INCR", KEYS[1])
if current == 1 then
    redis.call("PEXPIRE", KEYS[1], ARGV[1])
end
local pttl = redis.call("PTTL", KEYS[1])
return {current, pttl}
`)

func NewRedis(ctx context.Context, addr, password string, db int) (*RedisStore, error) {
	rdb := redis.NewClient(&redis.Options{Addr: addr, Password: password, DB: db})
	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("cache: redis ping: %w", err)
	}
	return &RedisStore{client: rdb}, nil
}

func (r *RedisStore) AllowRate(ctx context.Context, key string, limit int, window time.Duration) (bool, int, time.Duration, error) {
	res, err := rateScript.Run(ctx, r.client, []string{"ub:rate:" + key}, window.Milliseconds()).Int64Slice()
	if err != nil {
		return true, 0, 0, err
	}
	count := int(res[0])
	pttl := time.Duration(res[1]) * time.Millisecond
	if count > limit {
		return false, 0, pttl, nil
	}
	return true, limit - count, 0, nil
}

func (r *RedisStore) Ping(ctx context.Context) error { return r.client.Ping(ctx).Err() }
func (r *RedisStore) Close() error                   { return r.client.Close() }
