package seed

import (
	"bytes"
	"context"
	"embed"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/domain/federated"
)

// flData holds the synthetic federated learning rows written by
// trainer/sim/generate.py: one file per demo hospital (column split = train or
// holdout) and network_test.csv, the same on every hospital. Never real
// patients (docs/federated-learning.md section 12).
//
// The CSVs are generated, not committed (fl/README.md): the folder is embedded so the build works without them.
//
//go:embed fl
var flData embed.FS

// SeedFederated loads this hospital's training rows and the shared test set.
func SeedFederated(ctx context.Context, q *sqlc.Queries, env *Env) error {
	if err := q.TruncateFederated(ctx); err != nil {
		return err
	}
	own, err := flData.ReadFile("fl/" + env.Node + ".csv")
	if errors.Is(err, fs.ErrNotExist) {
		return nil // no generated rows for this node: nothing to train (make trainer-sim)
	}
	if err != nil {
		return fmt.Errorf("federated learning rows for %s: %w", env.Node, err)
	}
	if err := loadSamples(ctx, q, env, own, ""); err != nil {
		return fmt.Errorf("%s.csv: %w", env.Node, err)
	}
	test, err := flData.ReadFile("fl/network_test.csv")
	if err != nil {
		return err
	}
	if err := loadSamples(ctx, q, env, test, "network_test"); err != nil {
		return fmt.Errorf("network_test.csv: %w", err)
	}
	return nil
}

// loadSamples inserts the rows of one CSV. split is the split of every row, or
// empty when the file has a split column.
func loadSamples(ctx context.Context, q *sqlc.Queries, env *Env, data []byte, split string) error {
	r := csv.NewReader(bytes.NewReader(data))
	header, err := r.Read()
	if err != nil {
		return err
	}
	col := map[string]int{}
	for i, h := range header {
		col[h] = i
	}
	need := []string{"age", "sex", "department_id", "heart_rate", "systolic_bp", "spo2", "temperature", "resp_rate", "label"}
	if split == "" {
		need = append(need, "split")
	}
	for _, h := range need {
		if _, ok := col[h]; !ok {
			return fmt.Errorf("missing column %q", h)
		}
	}
	for line := 2; ; line++ {
		rec, err := r.Read()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		num := func(name string) (float32, error) {
			v, err := strconv.ParseFloat(rec[col[name]], 32)
			if err != nil {
				return 0, fmt.Errorf("line %d %s: %w", line, name, err)
			}
			return float32(v), nil
		}
		p := sqlc.InsertFLSampleParams{
			ID: env.IDs.New(), Task: federated.TaskCriticalRisk, Split: split, Sex: rec[col["sex"]],
			DepartmentID: rec[col["department_id"]], Label: rec[col["label"]] == "1",
		}
		if split == "" {
			p.Split = rec[col["split"]]
		}
		for _, f := range []struct {
			name string
			dst  *float32
		}{
			{"age", &p.Age}, {"heart_rate", &p.HeartRate}, {"systolic_bp", &p.SystolicBp}, {"spo2", &p.Spo2},
			{"temperature", &p.Temperature}, {"resp_rate", &p.RespRate},
		} {
			if *f.dst, err = num(f.name); err != nil {
				return err
			}
		}
		if err := q.InsertFLSample(ctx, p); err != nil {
			return fmt.Errorf("line %d: %w", line, err)
		}
	}
}
