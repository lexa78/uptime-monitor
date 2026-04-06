package models

import (
	"net/url"
	"strings"
)

type Monitor struct {
	Id       int    `json:"id"`
	Url      string `json:"url"`
	Interval int    `json:"interval"`
	Status   string `json:"status"`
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

func (m *Monitor) Validate() bool {
	if m.Url == "" || m.Interval == 0 {
		return false
	}

	if m.Interval < 1 {
		return false
	}

	isValidUrl := validateUrl(m.Url)

	return true && isValidUrl
}
