package storage

import (
	"errors"
	"sync"
	"uptime-monitor/internal/models"
)

var MonitorNotFoundError = errors.New("monitor not found")

type Storage struct {
	mu       sync.RWMutex
	monitors map[int]*models.Monitor
	lastId   int
}

func (s *Storage) GetMonitorsMap() map[int]*models.Monitor {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.monitors
}

func NewStorage() *Storage {
	return &Storage{
		monitors: make(map[int]*models.Monitor),
	}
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

func (s *Storage) GetById(id int) (*models.Monitor, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	monitor, ok := s.monitors[id]
	if !ok {
		return nil, MonitorNotFoundError
	}

	return monitor, nil
}

func (s *Storage) Delete(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.monitors, id)
}
