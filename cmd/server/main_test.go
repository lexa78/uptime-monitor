package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"uptime-monitor/internal/handlers"
	"uptime-monitor/internal/models"
	"uptime-monitor/internal/storage"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCreateMonitor(t *testing.T) {
	ts := createServer("/monitors")
	mainStorage := storage.NewStorage()
	defer func() {
		ts.Close()
		storage.ResetMainStorage()
	}()

	testCases := []struct {
		name        string
		body        io.Reader
		statusCode  int
		contentType string
		expectedId  int
	}{
		{
			name:        "positive create",
			body:        strings.NewReader(`{"url":"https://example.com","interval":58}`),
			statusCode:  http.StatusCreated,
			contentType: "application/json",
			expectedId:  1,
		},
		{
			name:       "create with empty body",
			body:       strings.NewReader("{}"),
			statusCode: http.StatusBadRequest,
		},
		{
			name:       "create without interval",
			body:       strings.NewReader(`{"url":"https://example.com"}`),
			statusCode: http.StatusBadRequest,
		},
		{
			name:       "create with float interval",
			body:       strings.NewReader(`{"url":"https://example.com","interval":22.05}`),
			statusCode: http.StatusBadRequest,
		},
		{
			name:       "not valid json",
			body:       strings.NewReader(`{"url":"https://example.com","interval":60,}`),
			statusCode: http.StatusBadRequest,
		},
		{
			name:       "create without url",
			body:       strings.NewReader(`{"interval":58}`),
			statusCode: http.StatusBadRequest,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var (
				respErr error = nil
				resp    *http.Response
			)
			resp, respErr = http.Post(ts.URL+"/monitors", "application/json", tc.body)
			require.NoError(t, respErr)
			require.NotNil(t, resp)
			assert.Equal(t, tc.statusCode, resp.StatusCode)
			if tc.contentType != "" {
				assert.Equal(t, tc.contentType, resp.Header.Get("Content-Type"))
			}
			if tc.statusCode == http.StatusCreated {
				respBody, _ := io.ReadAll(resp.Body)
				defer func(Body io.ReadCloser) {
					err := Body.Close()
					if err != nil {
						log.Fatalf("close body error %v", err)
					}
				}(resp.Body)

				receivedMonitor := &models.Monitor{}
				err := json.Unmarshal(respBody, receivedMonitor)
				if err != nil {
					log.Fatalf("unmarshal body error %v", err)
				}

				assert.Equal(t, tc.expectedId, receivedMonitor.Id)
				assert.Equal(t, "https://example.com", receivedMonitor.Url)
				assert.Equal(t, 1, mainStorage.GetMonitorsAmount())
			} else {
				assert.Equal(t, 1, mainStorage.GetMonitorsAmount())
			}
		})
	}
}

func TestRaceWhenCreate(t *testing.T) {
	s := storage.NewStorage()
	defer storage.ResetMainStorage()

	fillStorage(s, 100)

	assert.Equal(t, 100, s.GetMonitorsAmount())
}

func TestStorage(t *testing.T) {
	s := storage.NewStorage()
	defer storage.ResetMainStorage()

	fillStorage(s, 10)

	require.Equal(t, 10, s.GetMonitorsAmount())
	expectedMonIds := map[int]struct{}{
		1:  {},
		2:  {},
		3:  {},
		4:  {},
		5:  {},
		6:  {},
		7:  {},
		8:  {},
		9:  {},
		10: {},
	}
	for id := range s.GetMonitorsMap() {
		_, ok := expectedMonIds[id]
		assert.True(t, ok)
	}
}

func TestGetMonitors(t *testing.T) {
	ts := createServer("/monitors")
	mainStorage := storage.NewStorage()
	defer func() {
		ts.Close()
		storage.ResetMainStorage()
	}()

	fillStorage(mainStorage, 5)

	resp, respErr := http.Get(ts.URL + "/monitors")
	require.NoError(t, respErr)
	require.NotNil(t, resp)
	assert.Equal(t, 200, resp.StatusCode)
	assert.Equal(t, "application/json", resp.Header.Get("Content-Type"))

	respBody, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	defer func(Body io.ReadCloser) {
		err = Body.Close()
		if err != nil {
			log.Fatalf("close body error %v", err)
		}
	}(resp.Body)

	var monitorStorage []*models.Monitor
	err = json.Unmarshal(respBody, &monitorStorage)
	if err != nil {
		log.Fatalf("unmarshal body error %v", err)
	}
	require.Equal(t, 5, len(monitorStorage))
	for _, mon := range monitorStorage {
		receivedMon, err := mainStorage.GetById(mon.Id)
		require.NoError(t, err)
		assert.Equal(t, mon, receivedMon)
	}
}

func TestGetMonitorByID(t *testing.T) {
	ts := createServer("/monitors/")
	mainStorage := storage.NewStorage()
	defer func() {
		ts.Close()
		storage.ResetMainStorage()
	}()

	for i := range 5 {
		idx := i + 1
		mon := models.Monitor{
			Status:   "active",
			Url:      fmt.Sprintf("https://example%d.com", idx),
			Interval: 22,
		}
		mainStorage.AddMonitor(&mon)
	}

	resp, respErr := http.Get(ts.URL + "/monitors/3")
	require.NoError(t, respErr)
	require.NotNil(t, resp)
	require.Equal(t, 200, resp.StatusCode)
	assert.Equal(t, "application/json", resp.Header.Get("Content-Type"))

	respBody, _ := io.ReadAll(resp.Body)
	defer func(Body io.ReadCloser) {
		err := Body.Close()
		if err != nil {
			log.Fatalf("close body error %v", err)
		}
	}(resp.Body)

	receivedMonitor := &models.Monitor{}

	err := json.Unmarshal(respBody, receivedMonitor)
	if err != nil {
		log.Fatalf("unmarshal body error %v", err)
	}
	monitorFromStore, err := mainStorage.GetById(receivedMonitor.Id)
	require.Nil(t, err)
	assert.Equal(t, monitorFromStore, receivedMonitor)
	assert.Equal(t, 3, receivedMonitor.Id)
	assert.Equal(t, "https://example3.com", receivedMonitor.Url)
}

func TestDeleteMonitor(t *testing.T) {
	ts := createServer("/monitors/")
	mainStorage := storage.NewStorage()
	defer func() {
		ts.Close()
		storage.ResetMainStorage()
	}()

	fillStorage(mainStorage, 8)

	req, respErr := http.NewRequest(http.MethodDelete, ts.URL+"/monitors/6", nil)
	require.NoError(t, respErr)

	client := &http.Client{}
	resp, respErr := client.Do(req)
	require.NoError(t, respErr)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusNoContent, resp.StatusCode)
	assert.Equal(t, 7, mainStorage.GetMonitorsAmount())
	for id := 1; id <= 8; id++ {
		mon, err := mainStorage.GetById(id)
		if id == 6 {
			assert.Error(t, err)
			assert.True(t, errors.Is(err, storage.MonitorNotFoundError))
		} else {
			assert.Nil(t, err)
			assert.Equal(t, id, mon.Id)
		}
	}
}

func TestRaceWhenDelete(t *testing.T) {
	var wg sync.WaitGroup
	s := storage.NewStorage()
	defer storage.ResetMainStorage()

	fillStorage(s, 100)
	assert.Equal(t, 100, s.GetMonitorsAmount())

	for i := range 100 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			s.Delete(id)
		}(i)
	}

	wg.Wait()

	assert.Equal(t, 1, s.GetMonitorsAmount())
	mon, err := s.GetById(100)
	require.NoError(t, err)
	assert.Equal(t, 100, mon.Id)
}

func createServer(path string) *httptest.Server {
	mux := http.NewServeMux()

	if path == "/monitors" {
		mux.HandleFunc(path, handlers.HandleMonitors)
	} else {
		mux.HandleFunc(path, handlers.HandleMonitorByID)
	}

	return httptest.NewServer(mux)
}

func fillStorage(s *storage.Storage, monAmount int) {
	var wg sync.WaitGroup

	for i := range monAmount {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			mon := models.Monitor{
				Status:   "active",
				Url:      fmt.Sprintf("https://example%d.com", i),
				Interval: 22,
			}
			s.AddMonitor(&mon)
		}(i)
	}

	wg.Wait()
}
