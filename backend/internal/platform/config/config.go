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
	FilesDir    string        // where patient file attachments are stored (a volume per node)
	// SurveillanceInterval is how often the outbreak detector scans this hospital's admissions.
	SurveillanceInterval time.Duration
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
		FilesDir:    r.String("FILES_DIR", "./.data/files"),

		SurveillanceInterval: r.Duration("SURVEILLANCE_INTERVAL", 15*time.Minute),
	}
	if err := r.Err(); err != nil {
		return Node{}, fmt.Errorf("node config: %w", err)
	}
	return c, nil
}
