package raftnode

import "github.com/hikiuzrx/saga/pkg/json"

func jsonMarshal(v any) ([]byte, error) { return json.Marshal(v) }
