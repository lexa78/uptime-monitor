package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"uptime-monitor/internal/models"
	"uptime-monitor/internal/storage"
	"uptime-monitor/internal/worker"
)

var (
	UnmarshalJsonError            = errors.New("error unmarshalling json")
	InvalidBodyCreateMonitorError = errors.New("necessary fields are not valid")
)

type ApiService struct{}

func NewApiService() *ApiService {
	return &ApiService{}
}

func (s ApiService) GetMonitorsWithoutHistory(mainStorage *storage.Storage) ([]byte, error) {
	allMonitors := mainStorage.GetAll()
	result := make([]models.MonitorNoHistory, len(allMonitors))
	for i, m := range allMonitors {
		result[i] = models.MonitorNoHistory{Monitor: m}
	}

	jsonData, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}

	return jsonData, nil
}

func (s ApiService) GetMonitorFromRequestBodyAndValidate(body []byte) (*models.Monitor, error) {
	mon := models.Monitor{
		Status:    models.ActiveStatus,
		ItHistory: make([]*models.History, 0, models.MaxHistoryRec),
	}
	err := json.Unmarshal(body, &mon)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", UnmarshalJsonError, err)
	}

	isValid := mon.Validate()
	if !isValid {
		return nil, InvalidBodyCreateMonitorError
	}

	return &mon, nil
}

func (s ApiService) AddMonitorToStorageAndScheduler(mainStorage *storage.Storage, monitor *models.Monitor) {
	mainStorage.AddMonitor(monitor)
	worker.NewScheduler().AddMonitor(monitor)
}

func (s ApiService) MarshalAddedMonitor(monitor *models.Monitor) ([]byte, error) {
	jsonData, err := json.Marshal(models.MonitorNoHistory{
		Monitor: monitor,
		History: nil,
	})
	if err != nil {
		return nil, err
	}

	return jsonData, nil
}

func (s ApiService) GetMonitorIdFromPath(r *http.Request) (int, error) {
	parts := strings.Split(r.URL.Path, "/")
	idAsStr := parts[len(parts)-1]
	id, err := strconv.Atoi(idAsStr)
	if err != nil {
		return 0, err
	}

	return id, nil
}

func (s ApiService) GetMonitorFromStorageById(mainStorage *storage.Storage, id int) ([]byte, error) {
	monitor, err := mainStorage.GetSnapshotById(id)
	if err != nil {
		return nil, err
	}

	jsonData, err := json.Marshal(monitor)
	if err != nil {
		return nil, err
	}

	return jsonData, nil
}
