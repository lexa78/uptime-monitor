package models

type Monitor struct {
	Id       int    `json:"id"`
	Url      string `json:"url"`
	Interval int    `json:"interval"`
	Status   string `json:"status"`
}

func (m *Monitor) Validate() bool {
	if m.Url == "" || m.Interval == 0 {
		return false
	}

	return true
}
