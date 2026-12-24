// Package session menyediakan adapter SessionUsageStore di memori.
package session

import (
	"container/list"
	"sync"

	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
	"github.com/keyzerra/claude-code-router-go/internal/port"
)

// DefaultCapacity sama dengan kode asli: 100 sesi.
const DefaultCapacity = 100

// MemoryLRU menyimpan usage per sesi; sesi yang paling lama tidak dipakai
// dibuang saat kapasitas penuh. Aman dipakai bersamaan oleh banyak request.
type MemoryLRU struct {
	mu       sync.Mutex
	capacity int
	order    *list.List // depan = paling baru dipakai
	items    map[model.SessionID]*list.Element
}

type entry struct {
	id    model.SessionID
	usage model.Usage
}

var _ port.SessionUsageStore = (*MemoryLRU)(nil)

// NewMemoryLRU membuat store dengan kapasitas tertentu.
func NewMemoryLRU(capacity int) *MemoryLRU {
	if capacity <= 0 {
		capacity = DefaultCapacity
	}
	return &MemoryLRU{
		capacity: capacity,
		order:    list.New(),
		items:    make(map[model.SessionID]*list.Element, capacity),
	}
}

// Get mengambil usage sesi dan menandainya sebagai baru dipakai.
func (m *MemoryLRU) Get(id model.SessionID) (model.Usage, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	el, ok := m.items[id]
	if !ok {
		return model.Usage{}, false
	}
	m.order.MoveToFront(el)
	return el.Value.(*entry).usage, true
}

// Put menyimpan usage sesi.
func (m *MemoryLRU) Put(id model.SessionID, u model.Usage) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if el, ok := m.items[id]; ok {
		el.Value.(*entry).usage = u
		m.order.MoveToFront(el)
		return
	}
	if m.order.Len() >= m.capacity {
		oldest := m.order.Back()
		m.order.Remove(oldest)
		delete(m.items, oldest.Value.(*entry).id)
	}
	m.items[id] = m.order.PushFront(&entry{id: id, usage: u})
}

// Len mengembalikan jumlah sesi yang tersimpan.
func (m *MemoryLRU) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.order.Len()
}
