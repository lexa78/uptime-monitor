package storage

import (
	"errors"
	"sync"
	"uptime-monitor/internal/models"
)

var (
	MonitorNotFoundError = errors.New("monitor not found")
	mainStorage          *Storage
	once                 sync.Once
)

type Storage struct {
	mu       sync.RWMutex
	monitors map[int]*models.Monitor
	lastId   int
}

func NewStorage() *Storage {
	once.Do(func() {
		mainStorage = &Storage{
			monitors: make(map[int]*models.Monitor),
		}
	})

	return mainStorage
}

func ResetMainStorage() {
	once = sync.Once{}
	mainStorage = nil
}

func (s *Storage) GetMonitorsMap() map[int]*models.Monitor {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make(map[int]*models.Monitor, len(s.monitors))
	for k, v := range s.monitors {
		snapshot := v.Snapshot()
		result[k] = snapshot
	}

	return result
}

func (s *Storage) GetMonitorsAmount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.monitors)
}

func (s *Storage) AddMonitor(monitor *models.Monitor) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastId++
	monitor.Id = s.lastId
	s.monitors[monitor.Id] = monitor
}

func (s *Storage) GetAll() []*models.Monitor {
	s.mu.RLock()
	defer s.mu.RUnlock()
	monitors := make([]*models.Monitor, 0, len(s.monitors))
	for _, monitor := range s.monitors {
		monitors = append(monitors, monitor)
	}

	return monitors
}

func (s *Storage) GetSnapshotsOfAll() []*models.Monitor {
	s.mu.RLock()
	defer s.mu.RUnlock()
	monitors := make([]*models.Monitor, 0, len(s.monitors))
	for _, m := range s.monitors {
		cp := m.Snapshot()
		monitors = append(monitors, cp)
	}

	return monitors
}

func (s *Storage) GetById(id int) (*models.Monitor, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	monitor, ok := s.monitors[id]
	if !ok {
		return nil, MonitorNotFoundError
	}

	return monitor, nil
}

func (s *Storage) GetSnapshotById(id int) (*models.Monitor, error) {
	monitor, err := s.GetById(id)
	if err != nil {
		return nil, err
	}

	return monitor.Snapshot(), nil
}

func (s *Storage) Delete(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.monitors, id)
}
