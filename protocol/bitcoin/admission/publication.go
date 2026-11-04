package admission

import "sync"

// Publication loads snapshot and lifecycle in one critical section. Readers keep
// immutable values; invalidation never mutates an already acquired snapshot.
type Publication struct {
	mu       sync.Mutex
	life     Lifecycle
	snapshot *Snapshot
}

func NewPublication(enabled bool) *Publication {
	return &Publication{life: Lifecycle{Enabled: enabled}}
}
func (p *Publication) Start() uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.life.Closed || !p.life.Enabled {
		return 0
	}
	if !p.life.Running {
		p.life.Generation++
		p.life.Running = true
		p.snapshot = nil
	}
	return p.life.Generation
}
func (p *Publication) Invalidate() uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.life.Generation++
	p.snapshot = nil
	return p.life.Generation
}
func (p *Publication) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.life.Generation++
	p.life.Closed = true
	p.life.Running = false
	p.snapshot = nil
}
func (p *Publication) Publish(s *Snapshot) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if s == nil || !p.life.Running || p.life.Closed || p.life.Generation != s.generation {
		return false
	}
	if p.snapshot != nil && p.snapshot.sequence >= s.sequence {
		return false
	}
	p.snapshot = s
	return true
}
func (p *Publication) Load() (*Snapshot, Lifecycle) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.snapshot, p.life
}
