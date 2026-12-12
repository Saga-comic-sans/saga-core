package federated

import (
	"context"
	"errors"

	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Trainer commands (docs/federated-learning.md section 8.1).
const (
	CmdInfo      = "info"
	CmdTrain     = "train"
	CmdAggregate = "aggregate"
	CmdEvaluate  = "evaluate"
	CmdPredict   = "predict"
)

// JobSchema is the "schema" field of every job.json.
const JobSchema = "saga.fl.job/v1"

// MaxBlobBytes caps a model blob, in a job result or in an event.
const MaxBlobBytes = 512 << 10

var (
	// ErrTrainerUnavailable: no trainer is configured or Docker cannot be reached.
	ErrTrainerUnavailable = errors.New("federated: trainer unavailable")
	// ErrTrainerTimeout: the job ran past its deadline and was stopped.
	ErrTrainerTimeout = errors.New("federated: trainer timeout")
)

// Job is one trainer run. The runner writes Files into a fresh job folder,
// writes job.json from the other fields, runs the trainer container on it and
// returns result.json. Paths in Inputs and Files are relative to the folder.
type Job struct {
	ID          uuid.UUID
	Command     string
	Task        string
	ModelKind   string
	Origin      string // this node's id, stamped on trees it trains
	Hyperparams map[string]any
	Inputs      map[string]any
	Files       map[string][]byte
}

// Result is what the trainer left behind. Output is result.json, nil when the
// trainer wrote none. A non-zero ExitCode is returned with a nil error: the
// caller reads Output for the trainer's own error message.
type Result struct {
	Output   []byte
	ExitCode int
	LogTail  string
}

// Trainer runs trainer jobs, one at a time.
type Trainer interface {
	Run(ctx context.Context, job Job) (Result, error)
}

// JobFile is the content of job.json.
type JobFile struct {
	Schema      string         `json:"schema"`
	JobID       string         `json:"job_id"`
	Command     string         `json:"command"`
	Task        string         `json:"task,omitempty"`
	ModelKind   string         `json:"model_kind,omitempty"`
	Origin      string         `json:"origin,omitempty"`
	Hyperparams map[string]any `json:"hyperparams"`
	Inputs      map[string]any `json:"inputs"`
	Output      string         `json:"output"`
}

// File renders job.json for j.
func (j Job) File() JobFile {
	hp, in := j.Hyperparams, j.Inputs
	if hp == nil {
		hp = map[string]any{}
	}
	if in == nil {
		in = map[string]any{}
	}
	return JobFile{
		Schema: JobSchema, JobID: j.ID.String(), Command: j.Command, Task: j.Task, ModelKind: j.ModelKind,
		Origin: j.Origin, Hyperparams: hp, Inputs: in, Output: "result.json",
	}
}
