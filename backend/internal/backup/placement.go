package backup

import (
	"crypto/sha256"
	"encoding/binary"
	"sort"
)

type Candidate struct {
	NodeID string
	City   string
}

type Placement struct {
	Replicas        []string `json:"replicas"`
	RF              int      `json:"rf"`
	UnderReplicated bool     `json:"under_replicated"`
}

func score(owner, member string) uint64 {
	h := sha256.Sum256([]byte(owner + "\x00" + member))
	return binary.BigEndian.Uint64(h[:8])
}

func Rank(owner string, members []Candidate) []Candidate {
	out := make([]Candidate, 0, len(members))
	for _, m := range members {
		if m.NodeID != owner {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		si, sj := score(owner, out[i].NodeID), score(owner, out[j].NodeID)
		if si != sj {
			return si > sj
		}
		return out[i].NodeID < out[j].NodeID
	})
	return out
}

func Place(owner string, members []Candidate, rf int, diverse bool) Placement {
	ranked := Rank(owner, members)
	p := Placement{RF: rf}
	if rf > len(ranked) {
		p.UnderReplicated = true
		for _, m := range ranked {
			p.Replicas = append(p.Replicas, m.NodeID)
		}
		return p
	}
	if !diverse {
		for _, m := range ranked[:rf] {
			p.Replicas = append(p.Replicas, m.NodeID)
		}
		return p
	}
	cities := map[string]bool{}
	var skipped []Candidate
	for _, m := range ranked {
		if len(p.Replicas) == rf {
			break
		}
		if m.City != "" && cities[m.City] {
			skipped = append(skipped, m)
			continue
		}
		cities[m.City] = m.City != ""
		p.Replicas = append(p.Replicas, m.NodeID)
	}
	for _, m := range skipped {
		if len(p.Replicas) == rf {
			break
		}
		p.Replicas = append(p.Replicas, m.NodeID)
	}
	return p
}
