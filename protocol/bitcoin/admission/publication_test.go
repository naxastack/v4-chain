package admission

import (
	"sync"
	"testing"
	"time"
)

func TestPublicationGenerationAndIsolation(t *testing.T) {
	p := NewPublication(true)
	g := p.Start()
	s, err := NewSnapshot(1, g, AcceptedView{}, time.Now(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Publish(s) {
		t.Fatal("publish")
	}
	old, _ := p.Load()
	p.Invalidate()
	if p.Publish(s) {
		t.Fatal("old generation republished")
	}
	if old == nil {
		t.Fatal("reader lost snapshot")
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				p.Load()
			}
		}()
	}
	p.Close()
	wg.Wait()
	if p.Start() != 0 {
		t.Fatal("restart closed publication")
	}
	_, life := p.Load()
	if !life.Closed || life.Running {
		t.Fatal("closed state")
	}
}

func TestConcurrentPublicationAndBindingReaders(t *testing.T) {
	p := NewPublication(true)
	g := p.Start()
	n := Need{Size: 10}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				s, l := p.Load()
				if s != nil && Check(s, l, AcceptedView{}, []Need{n}, time.Now(), DefaultPolicy()) != Ready {
					t.Error("torn publication")
				}
			}
		}()
	}
	for i := uint64(1); i <= 100; i++ {
		s, err := NewSnapshot(i, g, AcceptedView{}, time.Now(), []Binding{{Need: n, TxCount: 1}})
		if err != nil || !p.Publish(s) {
			t.Fatal(err)
		}
	}
	wg.Wait()
	p.Close()
}
