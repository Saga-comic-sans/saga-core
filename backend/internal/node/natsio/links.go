package natsio

import (
	"context"
	"sort"
	"sync"
)

type Links struct {
	base ConsumerConfig
	ctx  context.Context

	mu    sync.Mutex
	links map[string]*link
	wg    sync.WaitGroup
}

type link struct {
	url      string
	consumer *PeerConsumer
	cancel   context.CancelFunc
}

func NewLinks(ctx context.Context, base ConsumerConfig) *Links {
	return &Links{base: base, ctx: ctx, links: map[string]*link{}}
}

func (l *Links) Start(peer, url string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if cur, ok := l.links[peer]; ok {
		if cur.url == url {
			return false
		}
		cur.cancel()
		delete(l.links, peer)
	}
	cfg := l.base
	cfg.Peer, cfg.URL = peer, url
	c := NewPeerConsumer(cfg)
	ctx, cancel := context.WithCancel(l.ctx)
	l.links[peer] = &link{url: url, consumer: c, cancel: cancel}
	l.wg.Go(func() { c.Run(ctx) })
	return true
}

func (l *Links) Stop(peer string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cur, ok := l.links[peer]
	if !ok {
		return false
	}
	cur.cancel()
	delete(l.links, peer)
	return true
}

func (l *Links) Running() map[string]string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make(map[string]string, len(l.links))
	for p, k := range l.links {
		out[p] = k.url
	}
	return out
}

func (l *Links) Consumers() []*PeerConsumer {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]*PeerConsumer, 0, len(l.links))
	for _, k := range l.links {
		out = append(out, k.consumer)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Peer() < out[j].Peer() })
	return out
}

func (l *Links) Wait() { l.wg.Wait() }
