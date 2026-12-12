package store

import "context"

func (s *Store) DatabaseTimeline(ctx context.Context) (int, error) {
	t, err := s.Q(nil).DatabaseTimeline(ctx)
	return int(t), mapErr(err)
}
