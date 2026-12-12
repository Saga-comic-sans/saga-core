package federated

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strconv"
)

// Raw CSV columns the trainer reads; it does all featurisation itself.
var (
	sampleHeader  = []string{"age", "sex", "department_id", "heart_rate", "systolic_bp", "spo2", "temperature", "resp_rate", "label"}
	predictHeader = []string{"row_id", "age", "sex", "department_id", "heart_rate", "systolic_bp", "spo2", "temperature", "resp_rate"}
)

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func optNum(v *float64) string {
	if v == nil {
		return ""
	}
	return num(*v)
}

func samplesToCSV(rows []Sample) []byte {
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	_ = w.Write(sampleHeader)
	for _, r := range rows {
		label := "0"
		if r.Label {
			label = "1"
		}
		_ = w.Write([]string{num(r.Age), r.Sex, r.Department, num(r.HeartRate), num(r.SystolicBP), num(r.SpO2),
			num(r.Temperature), num(r.RespRate), label})
	}
	w.Flush()
	return b.Bytes()
}

func predictCSV(rows []PatientFeatures) []byte {
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	_ = w.Write(predictHeader)
	for _, r := range rows {
		_ = w.Write([]string{r.PatientID.String(), num(r.Age), r.Sex, r.Department, optNum(r.HeartRate), optNum(r.SystolicBP),
			optNum(r.SpO2), optNum(r.Temperature), ""})
	}
	w.Flush()
	return b.Bytes()
}

// samplesCSV renders one split of this hospital's training rows; nil when it has none.
func (s *Service) samplesCSV(ctx context.Context, task, split string) ([]byte, error) {
	rows, err := s.d.Repo.Samples(ctx, nil, task, split)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return samplesToCSV(rows), nil
}

// trainingFiles returns train.csv and holdout.csv for a task and the number of training rows.
func (s *Service) trainingFiles(ctx context.Context, task string) (map[string][]byte, int, error) {
	train, err := s.d.Repo.Samples(ctx, nil, task, "train")
	if err != nil {
		return nil, 0, err
	}
	if len(train) == 0 {
		return nil, 0, fmt.Errorf("no training rows for %s on this hospital", task)
	}
	holdout, err := s.d.Repo.Samples(ctx, nil, task, "holdout")
	if err != nil {
		return nil, 0, err
	}
	return map[string][]byte{"train.csv": samplesToCSV(train), "holdout.csv": samplesToCSV(holdout)}, len(train), nil
}
