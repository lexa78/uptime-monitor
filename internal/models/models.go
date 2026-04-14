package models

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	UpStatus      = "UP"
	DownStatus    = "DOWN"
	ActiveStatus  = "active"
	MaxHistoryRec = 3
)

type History struct {
	LastCheckTime   time.Time     `json:"lastCheckTime"`
	ResponseStatus  int           `json:"responseStatus"`
	RequestDuration time.Duration `json:"requestDuration"`
	ReceivedNetErr  error         `json:"requestNetError"`
	ReceivedSiteErr error         `json:"requestSiteError"`
}

type MonitorNoHistory struct {
	*Monitor
	History interface{} `json:"history,omitempty"`
}

type Monitor struct {
	Id            int        `json:"id"`
	Url           string     `json:"url"`
	Interval      int        `json:"interval"`
	Status        string     `json:"status"`
	LastCheckTime time.Time  `json:"-"`
	LastRespCode  int        `json:"-"`
	NextCheckTime time.Time  `json:"-"`
	ItHistory     []*History `json:"history"`
	FailAmount    int        `json:"-"`
	mu            sync.RWMutex
}

func (m *Monitor) SetNextCheckTime(next time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.NextCheckTime = next
}

func (m *Monitor) Validate() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Url == "" || m.Interval == 0 {
		return false
	}

	if m.Interval < 1 {
		return false
	}

	isValidUrl := validateUrl(m.Url)

	return isValidUrl
}

func (m *Monitor) UpdateMonitorAfterCheck(itHistory *History) {
	m.mu.Lock()
	defer m.mu.Unlock()

	//если были ошибки сайта или ошибок сети > 2 то DownStatus
	if itHistory.ReceivedSiteErr != nil ||
		itHistory.ResponseStatus >= http.StatusBadRequest {
		m.Status = DownStatus
	} else if itHistory.ReceivedNetErr != nil {
		m.FailAmount++
		if m.FailAmount > 2 {
			m.Status = DownStatus
		}
	} else {
		//в противном случае сайт работает, если были ошибки сети, обнуляем
		m.Status = UpStatus
		if m.FailAmount > 0 {
			m.FailAmount = 0
		}
	}

	// если в истории накопилось MaxHistoryRec записей, сдвигаем вверх
	if len(m.ItHistory) >= MaxHistoryRec {
		copy(m.ItHistory[:2], m.ItHistory[1:])
		m.ItHistory[2] = itHistory
	} else {
		m.ItHistory = append(m.ItHistory, itHistory)
	}

	m.LastCheckTime = itHistory.LastCheckTime
	m.LastRespCode = itHistory.ResponseStatus
}

func (m *Monitor) Snapshot() *Monitor {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// Копируем структуру (стек)
	// todo проверить на benchmark, лучше ли будет с sync.Pool
	cp := &Monitor{
		Id:            m.Id,
		Url:           m.Url,
		Interval:      m.Interval,
		Status:        m.Status,
		LastCheckTime: m.LastCheckTime,
		NextCheckTime: m.NextCheckTime,
		FailAmount:    m.FailAmount,
		LastRespCode:  m.LastRespCode,
	}

	// Копируем слайс, берем только указатели на объекты History
	if len(m.ItHistory) > 0 {
		cp.ItHistory = make([]*History, len(m.ItHistory))
		copy(cp.ItHistory, m.ItHistory)
	} else {
		cp.ItHistory = []*History(nil)
	}

	return cp
}

func validateUrl(raw string) bool {
	if strings.TrimSpace(raw) == "" {
		return false
	}

	if strings.Contains(raw, " ") {
		return false
	}

	u, err := url.ParseRequestURI(raw)
	if err != nil {
		return false
	}

	if u.Scheme == "" {
		return false
	}

	if u.Host == "" {
		return false
	}

	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}

	return true
}
