package session

import (
	"fmt"
	"sync"
	"testing"

	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
)

func TestPutGet(t *testing.T) {
	s := NewMemoryLRU(2)
	if _, ok := s.Get("x"); ok {
		t.Fatal("store kosong tidak boleh berisi")
	}
	s.Put("a", model.Usage{InputTokens: 1})
	s.Put("a", model.Usage{InputTokens: 2}) // timpa
	if u, ok := s.Get("a"); !ok || u.InputTokens != 2 {
		t.Fatalf("dapat %+v %v", u, ok)
	}
	if s.Len() != 1 {
		t.Fatalf("Len harus 1, dapat %d", s.Len())
	}
}

func TestEvictsLeastRecentlyUsed(t *testing.T) {
	s := NewMemoryLRU(2)
	s.Put("a", model.Usage{})
	s.Put("b", model.Usage{})
	s.Get("a")                // a jadi paling baru dipakai
	s.Put("c", model.Usage{}) // b yang dibuang
	if _, ok := s.Get("b"); ok {
		t.Fatal("b seharusnya sudah dibuang")
	}
	for _, id := range []model.SessionID{"a", "c"} {
		if _, ok := s.Get(id); !ok {
			t.Fatalf("%s seharusnya masih ada", id)
		}
	}
}

func TestDefaultCapacity(t *testing.T) {
	s := NewMemoryLRU(0)
	for i := range 150 {
		s.Put(model.SessionID(fmt.Sprint(i)), model.Usage{})
	}
	if s.Len() != DefaultCapacity {
		t.Fatalf("kapasitas harus %d, dapat %d", DefaultCapacity, s.Len())
	}
}

// Dijalankan dengan -race untuk memastikan aman dipakai bersamaan.
func TestConcurrentAccess(t *testing.T) {
	s := NewMemoryLRU(10)
	var wg sync.WaitGroup
	for i := range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id := model.SessionID(fmt.Sprint(i % 15))
			s.Put(id, model.Usage{InputTokens: i})
			s.Get(id)
		}()
	}
	wg.Wait()
	if s.Len() > 10 {
		t.Fatalf("melebihi kapasitas: %d", s.Len())
	}
}
