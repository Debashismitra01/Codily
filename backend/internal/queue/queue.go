package queue

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// main queue is a LIST (RPUSH/BLPOP), delayed queue is a ZSET scored by execute-at nanoseconds
type Queue struct {
	client     *redis.Client
	highKey    string
	mediumKey  string
	lowKey     string
	delayedKey string
	deadKey    string
}

func New(client *redis.Client, queueKey, delayedKey, deadKey string) *Queue {
	return &Queue{
		client:     client,
		highKey:    queueKey + ":high",
		mediumKey:  queueKey + ":medium",
		lowKey:     queueKey + ":low",
		delayedKey: delayedKey,
		deadKey:    deadKey,
	}
}

func (q *Queue) Enqueue(ctx context.Context, jobID string, priority string) error {
	if err := q.client.RPush(ctx, q.priorityKey(priority), jobID).Err(); err != nil {
		return fmt.Errorf("enqueue job %s: %w", jobID, err)
	}
	return nil
}

func (q *Queue) EnqueueDelayed(ctx context.Context, jobID string, executeAt time.Time) error {
	if err := q.client.ZAdd(ctx, q.delayedKey, redis.Z{
		Score:  float64(executeAt.UnixNano()),
		Member: jobID,
	}).Err(); err != nil {
		return fmt.Errorf("enqueue delayed job %s: %w", jobID, err)
	}
	return nil
}

// returns ("", nil) on timeout — normal, just means queue was empty
func (q *Queue) Dequeue(ctx context.Context, timeout time.Duration) (string, error) {
	result, err := q.client.BLPop(ctx, timeout, q.highKey, q.mediumKey, q.lowKey).Result()
	if err == redis.Nil {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("dequeue: %w", err)
	}
	// blpop returns [key, value]
	return result[1], nil
}

func (q *Queue) Remove(ctx context.Context, jobID string) error {
	pipe := q.client.Pipeline()
	pipe.LRem(ctx, q.highKey, 0, jobID)
	pipe.LRem(ctx, q.mediumKey, 0, jobID)
	pipe.LRem(ctx, q.lowKey, 0, jobID)
	pipe.ZRem(ctx, q.delayedKey, jobID)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("remove job %s: %w", jobID, err)
	}
	return nil
}

func (q *Queue) EnqueueDeadLetter(ctx context.Context, jobID string) error {
	if err := q.client.RPush(ctx, q.deadKey, jobID).Err(); err != nil {
		return fmt.Errorf("dead letter job %s: %w", jobID, err)
	}
	return nil
}

// promotes jobs from the delayed ZSET whose time has come, returns count moved
func (q *Queue) MoveDelayedReady(ctx context.Context) ([]string, error) {
	now := float64(time.Now().UnixNano())

	members, err := q.client.ZRangeByScore(ctx, q.delayedKey, &redis.ZRangeBy{
		Min: "-inf",
		Max: fmt.Sprintf("%f", now),
	}).Result()
	if err != nil {
		return nil, fmt.Errorf("range delayed: %w", err)
	}
	if len(members) == 0 {
		return nil, nil
	}

	return members, nil
}

func (q *Queue) Depth(ctx context.Context) (int64, error) {
	high, err := q.client.LLen(ctx, q.highKey).Result()
	if err != nil {
		return 0, err
	}
	medium, err := q.client.LLen(ctx, q.mediumKey).Result()
	if err != nil {
		return 0, err
	}
	low, err := q.client.LLen(ctx, q.lowKey).Result()
	if err != nil {
		return 0, err
	}
	return high + medium + low, nil
}

func (q *Queue) PromoteDelayed(ctx context.Context, jobID string, priority string) error {
	pipe := q.client.Pipeline()
	pipe.ZRem(ctx, q.delayedKey, jobID)
	pipe.RPush(ctx, q.priorityKey(priority), jobID)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("promote delayed job %s: %w", jobID, err)
	}
	return nil
}

func (q *Queue) priorityKey(priority string) string {
	switch priority {
	case "high":
		return q.highKey
	case "low":
		return q.lowKey
	default:
		return q.mediumKey
	}
}


func NewRedisClient(addr, password string) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       0,
	})
}
