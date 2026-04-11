package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"uptime-monitor/internal/models"
	"uptime-monitor/internal/storage"
	"uptime-monitor/internal/worker"
)

func HandleMonitors(w http.ResponseWriter, r *http.Request) {
	mainStorage := storage.NewStorage()
	switch r.Method {
	case http.MethodGet:
		allMonitors := mainStorage.GetAll()
		result := make([]models.MonitorNoHistory, len(allMonitors))
		for i, m := range allMonitors {
			result[i] = models.MonitorNoHistory{Monitor: m}
		}
		jsonData, err := json.Marshal(result)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, err = w.Write(jsonData)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

	case http.MethodPost:
		requestBody, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		defer func(Body io.ReadCloser) {
			err = Body.Close()
			if err != nil {
				http.Error(w, "Close of body error", http.StatusInternalServerError)
			}
		}(r.Body)

		isValid := json.Valid(requestBody)
		if !isValid {
			http.Error(w, "Json is invalid", http.StatusBadRequest)
			return
		}

		mon := models.Monitor{
			Status:    models.ActiveStatus,
			ItHistory: make([]*models.History, 0, models.MaxHistoryRec),
		}
		err = json.Unmarshal(requestBody, &mon)
		if err != nil {
			http.Error(w, "Unmarshal json error", http.StatusBadRequest)
			return
		}

		isValid = mon.Validate()
		if !isValid {
			http.Error(w, "Necessary fields are not valid", http.StatusBadRequest)
			return
		}

		mainStorage.AddMonitor(&mon)
		worker.NewScheduler().AddMonitor(&mon)

		jsonData, err := json.Marshal(models.MonitorNoHistory{
			Monitor: &mon,
			History: nil,
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, err = w.Write(jsonData)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func HandleMonitorByID(w http.ResponseWriter, r *http.Request) {
	mainStorage := storage.NewStorage()
	switch r.Method {
	case http.MethodGet:
		parts := strings.Split(r.URL.Path, "/")
		idAsStr := parts[len(parts)-1]
		id, err := strconv.Atoi(idAsStr)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
		}

		monitor, err := mainStorage.GetSnapshotById(id)
		if err != nil {
			if errors.Is(err, storage.MonitorNotFoundError) {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		jsonData, err := json.Marshal(monitor)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, err = w.Write(jsonData)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}

	case http.MethodDelete:
		parts := strings.Split(r.URL.Path, "/")
		idAsStr := parts[len(parts)-1]
		id, err := strconv.Atoi(idAsStr)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
		}

		monitor, err := mainStorage.GetById(id)
		if err != nil {
			if errors.Is(err, storage.MonitorNotFoundError) {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		mainStorage.Delete(monitor.Id)
		w.WriteHeader(http.StatusNoContent)

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}
