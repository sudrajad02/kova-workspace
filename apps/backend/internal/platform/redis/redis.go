package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	goredis "github.com/redis/go-redis/v9"
)

const TaskTypeAgentRunExecute = "agent_run:execute"

type AgentRunTaskPayload struct {
	AgentRunID  uuid.UUID `json:"agent_run_id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	ProjectID   uuid.UUID `json:"project_id"`
	IssueID     uuid.UUID `json:"issue_id"`
}

type Client struct {
	RDB   *goredis.Client
	Asynq *asynq.Client
}

func Connect(ctx context.Context, redisURL string) (*Client, error) {
	opts, err := goredis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("parse redis url: %w", err)
	}
	rdb := goredis.NewClient(opts)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := rdb.Ping(pingCtx).Err(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}

	asynqOpt, err := asynq.ParseRedisURI(redisURL)
	if err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("parse asynq redis uri: %w", err)
	}
	asynqClient := asynq.NewClient(asynqOpt)

	return &Client{
		RDB:   rdb,
		Asynq: asynqClient,
	}, nil
}

func (c *Client) Close() {
	if c.Asynq != nil {
		_ = c.Asynq.Close()
	}
	if c.RDB != nil {
		_ = c.RDB.Close()
	}
}

func (c *Client) EnqueueAgentRun(ctx context.Context, payload AgentRunTaskPayload) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	task := asynq.NewTask(TaskTypeAgentRunExecute, raw, asynq.MaxRetry(1), asynq.Timeout(25*time.Minute))
	_, err = c.Asynq.EnqueueContext(ctx, task)
	return err
}

func RunEventsChannel(runID uuid.UUID) string {
	return "todoflow:agent_run:" + runID.String() + ":events"
}

func RunCancelChannel(runID uuid.UUID) string {
	return "todoflow:agent_run:" + runID.String() + ":cancel"
}

func runCancelFlagKey(runID uuid.UUID) string {
	return "todoflow:agent_run:" + runID.String() + ":cancelled"
}

func (c *Client) PublishRunEvent(ctx context.Context, runID uuid.UUID, payload []byte) error {
	if c == nil || c.RDB == nil {
		return nil
	}
	return c.RDB.Publish(ctx, RunEventsChannel(runID), string(payload)).Err()
}

func (c *Client) SubscribeRunEvents(ctx context.Context, runID uuid.UUID) *goredis.PubSub {
	if c == nil || c.RDB == nil {
		return nil
	}
	return c.RDB.Subscribe(ctx, RunEventsChannel(runID))
}

func (c *Client) RequestRunCancel(ctx context.Context, runID uuid.UUID) error {
	if c == nil || c.RDB == nil {
		return nil
	}
	if err := c.RDB.Set(ctx, runCancelFlagKey(runID), "1", time.Hour).Err(); err != nil {
		return err
	}
	return c.RDB.Publish(ctx, RunCancelChannel(runID), "cancel").Err()
}

func (c *Client) IsRunCancelled(ctx context.Context, runID uuid.UUID) (bool, error) {
	if c == nil || c.RDB == nil {
		return false, nil
	}
	n, err := c.RDB.Exists(ctx, runCancelFlagKey(runID)).Result()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (c *Client) SubscribeRunCancel(ctx context.Context, runID uuid.UUID) *goredis.PubSub {
	if c == nil || c.RDB == nil {
		return nil
	}
	return c.RDB.Subscribe(ctx, RunCancelChannel(runID))
}

const workerHeartbeatKey = "todoflow:worker:heartbeat"

func (c *Client) SetWorkerHeartbeat(ctx context.Context, info string) error {
	if c == nil || c.RDB == nil {
		return nil
	}
	return c.RDB.Set(ctx, workerHeartbeatKey, info, 15*time.Second).Err()
}

func (c *Client) IsWorkerAlive(ctx context.Context) (bool, error) {
	if c == nil || c.RDB == nil {
		return false, nil
	}
	n, err := c.RDB.Exists(ctx, workerHeartbeatKey).Result()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}
