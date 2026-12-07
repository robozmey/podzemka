package domain

type MetroTopOptions struct {
	Search      string
	Direction   string
	Sort        string
	MinStations int
	MaxStations *int
	Limit       int
	Offset      int
}

type MetroTopItem struct {
	City
	StationCount int `json:"station_count"`
	LineCount    int `json:"line_count"`
}

type MetroTopResult struct {
	Items  []MetroTopItem `json:"items"`
	Total  int            `json:"total"`
	Limit  int            `json:"limit"`
	Offset int            `json:"offset"`
}
