// Package config loads each saga binary's configuration from the environment.
package config

import (
	"fmt"
	"time"

	"github.com/hikiuzrx/saga/pkg/env"
)

// Node configures cmd/node.
type Node struct {
	HospitalID  string // e.g. hospital_a
	DatabaseURL string
	NATSURL     string // local NATS leaf
	HTTPAddr    string
	LogLevel    string
	Demo        bool          // SAGA_DEMO=1: demo seeding, /dev/reset, invite codes in responses
	SessionTTL  time.Duration // sliding session expiry

	// Assistant language model (Grid AI, OpenAI-compatible API). An empty key
	// turns the model off; the node still starts and the assistant says so.
	GridAPIKey       string
	GridBaseURL      string
	GridModel        string
	AssistantTimeout time.Duration // one question, every model and tool step included
}

// LoadNode reads Node config from the environment.
func LoadNode() (Node, error) {
	var r env.Reader
	c := Node{
		HospitalID:  r.Required("HOSPITAL_ID"),
		DatabaseURL: r.Required("DATABASE_URL"),
		NATSURL:     r.Required("NATS_URL"),
		HTTPAddr:    r.String("HTTP_ADDR", ":8080"),
		LogLevel:    r.String("LOG_LEVEL", "info"),
		Demo:        r.Bool("SAGA_DEMO", false),
		SessionTTL:  r.Duration("SESSION_TTL", 12*time.Hour),

		GridAPIKey:       r.String("GRID_API_KEY", ""),
		GridBaseURL:      r.String("GRID_BASE_URL", "https://app.ai-grid.io/v1"),
		GridModel:        r.String("GRID_MODEL", "Qwen/Qwen3.8-27B"),
		AssistantTimeout: r.Duration("ASSISTANT_TIMEOUT", 90*time.Second),
	}
	if err := r.Err(); err != nil {
		return Node{}, fmt.Errorf("node config: %w", err)
	}
	return c, nil
}
