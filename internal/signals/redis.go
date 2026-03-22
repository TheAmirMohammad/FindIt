package signals

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// Redis implements Signals: capped lists for recents/sessions, SET EX for snapshots.
type Redis struct{ c *redis.Client }

func NewRedis(url string) (*Redis, error) {
	o, err := redis.ParseURL(url)
	if err != nil {
		return nil, err
	}
	return &Redis{redis.NewClient(o)}, nil
}

func (r *Redis) Close() error { return r.c.Close() }

func (r *Redis) Ping(ctx context.Context) error { return r.c.Ping(ctx).Err() }

func (r *Redis) PushRecent(ctx context.Context, user, item, typ string) error {
	k := "findit:recent:" + user
	p := r.c.Pipeline()
	p.LPush(ctx, k, encode(Interaction{item, typ}))
	p.LTrim(ctx, k, 0, MaxRecent-1)
	p.Expire(ctx, k, 30*24*time.Hour)
	_, err := p.Exec(ctx)
	return err
}

func (r *Redis) Recent(ctx context.Context, user string, n int) ([]Interaction, error) {
	vals, err := r.c.LRange(ctx, "findit:recent:"+user, 0, int64(n-1)).Result()
	out := make([]Interaction, len(vals))
	for i, v := range vals {
		out[i] = decode(v)
	}
	return out, err
}

func (r *Redis) SessionPush(ctx context.Context, session, item string) ([]string, error) {
	k := "findit:session:" + session
	p := r.c.Pipeline()
	prior := p.LRange(ctx, k, 0, -1)
	p.RPush(ctx, k, item)
	p.LTrim(ctx, k, -MaxSession, -1)
	p.Expire(ctx, k, 30*time.Minute)
	if _, err := p.Exec(ctx); err != nil {
		return nil, err
	}
	return prior.Val(), nil
}

func (r *Redis) SaveSnapshot(ctx context.Context, id string, data []byte, ttl time.Duration) error {
	return r.c.Set(ctx, "findit:snap:"+id, data, ttl).Err()
}

func (r *Redis) LoadSnapshot(ctx context.Context, id string) ([]byte, error) {
	b, err := r.c.Get(ctx, "findit:snap:"+id).Bytes()
	if err == redis.Nil {
		return nil, ErrExpired
	}
	return b, err
}
