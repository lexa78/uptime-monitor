package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"uptime-monitor/internal/services"
	"uptime-monitor/internal/storage"
)

func HandleMonitors(w http.ResponseWriter, r *http.Request) {
	mainStorage := storage.NewStorage()
	apiService := services.NewApiService()
	switch r.Method {
	case http.MethodGet:
		monitors, err := apiService.GetMonitorsWithoutHistory(mainStorage)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, err = w.Write(monitors)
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
				return
			}
		}(r.Body)

		isValid := json.Valid(requestBody)
		if !isValid {
			http.Error(w, "Json is invalid", http.StatusBadRequest)
			return
		}

		mon, err := apiService.GetMonitorFromRequestBodyAndValidate(requestBody)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		apiService.AddMonitorToStorageAndScheduler(mainStorage, mon)

		addedMonitor, err := apiService.MarshalAddedMonitor(mon)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, err = w.Write(addedMonitor)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

	default:
		w.Header().Set("Allow", "GET, POST, OPTIONS")
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func HandleMonitorByID(w http.ResponseWriter, r *http.Request) {
	mainStorage := storage.NewStorage()
	apiService := services.NewApiService()
	switch r.Method {
	case http.MethodGet:
		id, err := apiService.GetMonitorIdFromPath(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		monitor, err := apiService.GetMonitorFromStorageById(mainStorage, id)
		if err != nil {
			if errors.Is(err, storage.MonitorNotFoundError) {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, err = w.Write(monitor)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

	case http.MethodDelete:
		id, err := apiService.GetMonitorIdFromPath(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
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
		w.Header().Set("Allow", "GET, DELETE, OPTIONS")
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}
