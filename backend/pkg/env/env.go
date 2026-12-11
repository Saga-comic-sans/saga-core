// Package env reads typed values from environment variables.
//
// A Reader collects every problem it sees so a misconfigured process reports
// all missing or malformed variables at once instead of one per restart.
package env

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Reader accumulates lookup errors. The zero value is ready to use.
type Reader struct {
	errs []error
}

// String returns the value of key, or def when unset or empty.
func (r *Reader) String(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

// Required returns the value of key and records an error when it is missing.
func (r *Reader) Required(key string) string {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		r.errs = append(r.errs, fmt.Errorf("%s is required", key))
	}
	return v
}

// Int parses key as an int, returning def when unset.
func (r *Reader) Int(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		r.errs = append(r.errs, fmt.Errorf("%s: %w", key, err))
		return def
	}
	return n
}

// Bool parses key as a bool (1/0, true/false, ...), returning def when unset.
func (r *Reader) Bool(key string, def bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		r.errs = append(r.errs, fmt.Errorf("%s: %w", key, err))
		return def
	}
	return b
}

// Duration parses key as a time.Duration (e.g. "5s"), returning def when unset.
func (r *Reader) Duration(key string, def time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		r.errs = append(r.errs, fmt.Errorf("%s: %w", key, err))
		return def
	}
	return d
}

// List splits a comma-separated value, dropping blanks.
func (r *Reader) List(key string) []string {
	var out []string
	for _, p := range strings.Split(os.Getenv(key), ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Err returns all accumulated errors joined, or nil.
func (r *Reader) Err() error { return errors.Join(r.errs...) }
