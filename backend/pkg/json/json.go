package json

import (
	stdjson "encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

const MaxBodyBytes = 1 << 20

func Write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = stdjson.NewEncoder(w).Encode(v)
}

type ErrorBody struct {
	Error string `json:"error"`
}

func Error(w http.ResponseWriter, status int, msg string) {
	Write(w, status, ErrorBody{Error: msg})
}

func Decode(w http.ResponseWriter, r *http.Request, v any) error {
	dec := stdjson.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("json: invalid body: %w", err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("json: body must contain a single JSON object")
	}
	return nil
}

type RawMessage = stdjson.RawMessage

func Marshal(v any) ([]byte, error) { return stdjson.Marshal(v) }

func Unmarshal(data []byte, v any) error { return stdjson.Unmarshal(data, v) }

func Valid(data []byte) bool { return stdjson.Valid(data) }
