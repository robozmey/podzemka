package domain

type City struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type Station struct {
	ID          int      `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	WikidataID  string   `json:"wikidataId,omitempty"`
	X           int      `json:"x"`
	Y           int      `json:"y"`
	CityID      int      `json:"-"`
	Year        int      `json:"year,omitempty"`
	Latitude    *float64 `json:"lat,omitempty"`
	Longitude   *float64 `json:"lon,omitempty"`
	Aliases     []string `json:"-"`
}

type MetroLine struct {
	ID       int      `json:"id"`
	Ref      string   `json:"ref,omitempty"`
	Name     string   `json:"name"`
	Color    string   `json:"color"`
	Stations []int    `json:"stations"`
	Edges    [][2]int `json:"edges"`
}

type MetroSchema struct {
	City     City        `json:"city"`
	Stations []Station   `json:"stations"`
	Lines    []MetroLine `json:"lines"`
}
