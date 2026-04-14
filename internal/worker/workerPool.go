package worker

import (
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"
	"uptime-monitor/internal/models"
	"uptime-monitor/internal/storage"
)

const GoroutinesAmount = 5

var (
	jobsCh        = make(chan *job, GoroutinesAmount*2)
	resCh         = make(chan *checkResult, GoroutinesAmount*2)
	MainScheduler *Scheduler
	once          sync.Once
	mainStorage   = storage.NewStorage()
	wg            sync.WaitGroup
)

type job struct {
	monId int
	url   string
}

type checkResult struct {
	monId       int
	netErr      error
	siteErr     error
	lastCheckAt time.Time
	statusCode  int
	duration    time.Duration
}

type monitorData struct {
	id          int
	url         string
	interval    int
	nextCheckAt time.Time
	mu          sync.Mutex
}

func (md *monitorData) changeNextCheck() time.Time {
	md.mu.Lock()
	defer md.mu.Unlock()
	md.nextCheckAt = time.Now().Add(time.Duration(md.interval) * time.Second)

	return md.nextCheckAt
}

type Scheduler struct {
	mu       sync.RWMutex
	monitors []*monitorData
}

func NewScheduler() *Scheduler {
	once.Do(func() {
		MainScheduler = &Scheduler{
			monitors: make([]*monitorData, 0),
		}
	})

	return MainScheduler
}

func (s *Scheduler) getMonitors() []*monitorData {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.monitors
}

func (s *Scheduler) AddMonitor(monitor *models.Monitor) {
	interval := max(monitor.Interval, 30)
	mon := monitorData{
		id:          monitor.Id,
		url:         monitor.Url,
		interval:    interval,
		nextCheckAt: time.Now().Add(time.Duration(interval) * time.Second),
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.monitors = append(s.monitors, &mon)
}

func (s *Scheduler) Run(stopSchedulerCh chan struct{}) {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case now := <-ticker.C:
			for _, mon := range s.getMonitors() {
				if now.After(mon.nextCheckAt) {
					// тут, похоже, sync.Pool не нужен
					jobForHandle := &job{mon.id, mon.url}
					select {
					case jobsCh <- jobForHandle:
						mon.changeNextCheck()
						go changeNextCheckAtMainMonitor(mon.id, mon.nextCheckAt)
					default:
						slog.Error(
							"Channel jobsCh is full. Monitor is not checked.",
							"mon url", mon.url,
						)
					}
				}
			}

		case <-stopSchedulerCh: // Остановка по контексту
			// закрываем канал jobsCh
			close(jobsCh)
			slog.Info("  → Scheduler is stopped.")
			return
		}
	}
}

func Pool() {
	var netErr net.Error
	client := http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        100,
			MaxIdleConnsPerHost: 10,
		},
	}
	wg.Add(GoroutinesAmount)
	for range GoroutinesAmount {
		go func() {
			defer wg.Done()

			for receivedJob := range jobsCh {
				start := time.Now()
				// todo проверить на benchmark, лучше ли будет с sync.Pool
				res := &checkResult{
					monId:       receivedJob.monId,
					lastCheckAt: start,
				}

				resp, err := client.Get(receivedJob.url)
				if err != nil {
					if errors.As(err, &netErr) && netErr.Timeout() {
						res.netErr = err
					} else {
						res.siteErr = err
					}
					res.duration = time.Since(start)
					resCh <- res
					continue
				}

				// для того, чтобы сохранился keep-alive, нужно вычитать body
				_, err = io.Copy(io.Discard, resp.Body)
				if err != nil {
					slog.Error("Copy resp body Pool error", "err", err.Error())
				}
				err = resp.Body.Close()
				if err != nil {
					slog.Error("Close resp body Pool error", "err", err.Error())
				}

				res.duration = time.Since(start)
				res.statusCode = resp.StatusCode
				resCh <- res
			}
		}()
	}

	go func() {
		wg.Wait()
		// когда закроется канал jobsCh, все работы вычитаются и после последней работы закрываем resCh
		close(resCh)
		slog.Info("  → Worker pool stopped.")
	}()
}

func ResultHandler() {
	go func() {
		for res := range resCh {
			monitor, err := mainStorage.GetById(res.monId)
			if err != nil {
				slog.Error("Get result monitor from mainStorage error", "err", err.Error())
				continue
			}

			// todo проверить на benchmark, лучше ли будет с sync.Pool
			currentHistory := &models.History{
				LastCheckTime:   res.lastCheckAt,
				ResponseStatus:  res.statusCode,
				RequestDuration: res.duration,
				ReceivedNetErr:  res.netErr,
				ReceivedSiteErr: res.siteErr,
			}

			monitor.UpdateMonitorAfterCheck(currentHistory)
		}
		slog.Info("  → Result handler is stopped.")
	}()
}

func changeNextCheckAtMainMonitor(id int, next time.Time) {
	mon, err := mainStorage.GetById(id)
	if err != nil {
		return
	}

	mon.SetNextCheckTime(next)
}
