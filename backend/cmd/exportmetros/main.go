package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed query.rq
var query string

type entity struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type system struct {
	entity
	Territories      []entity  `json:"administrativeTerritories"`
	Countries        []entity  `json:"countries"`
	OpeningDates     []string  `json:"openingDates"`
	InceptionDates   []string  `json:"inceptionDates"`
	ClosureDates     []string  `json:"closureDates"`
	DissolutionDates []string  `json:"dissolutionDates"`
	Statuses         []entity  `json:"operatingStatuses"`
	Types            []entity  `json:"types"`
	Parents          []entity  `json:"parentSystems"`
	Openings         []opening `json:"openingEvidence"`
	DirectMetro      bool      `json:"directMetro"`
	Line             bool      `json:"isLine"`
	Station          bool      `json:"isStation"`
	OtherRail        bool      `json:"hasOtherRailType"`
	Airport          bool      `json:"isAirportTransport"`
	Evidence         string    `json:"operatingEvidence"`
	Reasons          []string  `json:"reviewReasons"`
}

type opening struct {
	Date      string `json:"date"`
	Precision int    `json:"precision"`
}
type catalog struct {
	Source      string    `json:"source"`
	RetrievedAt time.Time `json:"retrievedAt"`
	Selection   string    `json:"selection"`
	Systems     []system  `json:"systems"`
	Review      []system  `json:"review"`
	Version     int       `json:"version"`
}
type value struct {
	Value string `json:"value"`
}
type binding map[string]value

func fetch(ctx context.Context, client *http.Client, endpoint string) ([]system, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := u.Query()
	params.Set("query", query)
	params.Set("format", "json")
	u.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/sparql-results+json")
	req.Header.Set("User-Agent", "PodzemkaMetroCatalog/1.0 (https://github.com/robozmey/podzemka)")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Wikidata HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	var result struct {
		Results struct {
			Bindings []binding `json:"bindings"`
		} `json:"results"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("decode Wikidata: %w", err)
	}
	byID := map[string]*system{}
	for _, row := range result.Results.Bindings {
		metro, err := readEntity(row, "metro")
		if err != nil {
			return nil, err
		}
		s := byID[metro.ID]
		if s == nil {
			s = &system{entity: metro, Territories: []entity{}, Countries: []entity{}, OpeningDates: []string{}}
			byID[metro.ID] = s
		}
		for key, target := range map[string]*[]string{"opened": &s.OpeningDates, "inception": &s.InceptionDates, "closed": &s.ClosureDates, "ended": &s.DissolutionDates} {
			date := row[key].Value
			if date == "" {
				continue
			}
			if _, err := time.Parse(time.RFC3339, date); err != nil {
				return nil, fmt.Errorf("invalid %s date for %s: %q", key, metro.ID, date)
			}
			if !contains(*target, date) {
				*target = append(*target, date)
			}
		}
		if date := row["opened"].Value; date != "" {
			precision, err := strconv.Atoi(row["openingPrecision"].Value)
			if err != nil || precision < 0 || precision > 14 {
				return nil, fmt.Errorf("invalid opening precision for %s", metro.ID)
			}
			e := opening{Date: date, Precision: precision}
			found := false
			for _, old := range s.Openings {
				if old == e {
					found = true
				}
			}
			if !found {
				s.Openings = append(s.Openings, e)
			}
		}
		s.DirectMetro = s.DirectMetro || row["directMetro"].Value == "true"
		s.Line = s.Line || row["line"].Value == "true"
		s.Station = s.Station || row["station"].Value == "true"
		s.OtherRail = s.OtherRail || row["otherRail"].Value == "true"
		s.Airport = s.Airport || row["airport"].Value == "true"
		for key, target := range map[string]*[]entity{"city": &s.Territories, "country": &s.Countries, "status": &s.Statuses, "type": &s.Types, "parent": &s.Parents} {
			if row[key].Value == "" {
				continue
			}
			e, err := readEntity(row, key)
			if err != nil {
				return nil, err
			}
			found := false
			for _, old := range *target {
				if old.ID == e.ID {
					found = true
				}
			}
			if !found {
				*target = append(*target, e)
			}
		}
	}
	out := make([]system, 0, len(byID))
	for _, s := range byID {
		sort.Strings(s.OpeningDates)
		for _, dates := range [][]string{s.InceptionDates, s.ClosureDates, s.DissolutionDates} {
			sort.Strings(dates)
		}
		for _, entities := range [][]entity{s.Territories, s.Countries, s.Statuses, s.Types, s.Parents} {
			sort.Slice(entities, func(i, j int) bool { return entities[i].ID < entities[j].ID })
		}
		sort.Slice(s.Openings, func(i, j int) bool {
			if s.Openings[i].Date == s.Openings[j].Date {
				return s.Openings[i].Precision < s.Openings[j].Precision
			}
			return s.Openings[i].Date < s.Openings[j].Date
		})
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	if len(out) == 0 {
		return nil, fmt.Errorf("empty catalog: existing output was not changed")
	}
	return out, nil
}
func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
func readEntity(row binding, key string) (entity, error) {
	raw := row[key].Value
	id := raw[strings.LastIndex(raw, "/")+1:]
	if len(id) < 2 || id[0] != 'Q' || strings.Trim(id[1:], "0123456789") != "" {
		return entity{}, fmt.Errorf("invalid %s entity: %q", key, raw)
	}
	name := row[key+"Label"].Value
	if name == "" {
		name = id
	}
	return entity{ID: id, Name: name}, nil
}
func run() error {
	output := flag.String("output", "data/metro-systems.wikidata.json", "output JSON file")
	endpoint := flag.String("endpoint", "https://query.wikidata.org/sparql", "SPARQL endpoint")
	timeout := flag.Duration("timeout", 2*time.Minute, "request timeout")
	flag.Parse()
	if *timeout <= 0 {
		return fmt.Errorf("timeout must be positive")
	}
	if _, err := os.Stat(*output); err == nil {
		return fmt.Errorf("catalog %s already exists; edit systems and review there, or use -output with a new filename", *output)
	} else if !os.IsNotExist(err) {
		return err
	}
	systems, err := fetch(context.Background(), &http.Client{Timeout: *timeout}, *endpoint)
	if err != nil {
		return err
	}
	result := catalog{
		Version: 3, Source: *endpoint, RetrievedAt: time.Now().UTC(),
		Selection: "Unfiltered Wikidata candidates are placed in review. Move accepted records to systems and remove rejected records in this file. P131 territories are not necessarily cities.",
		Systems:   []system{}, Review: systems,
	}
	if err := saveCatalog(*output, result); err != nil {
		return err
	}
	log.Printf("exported %d systems, %d requiring review to %s", len(result.Systems), len(result.Review), *output)
	return nil
}

func saveCatalog(output string, result catalog) error {
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(output), 0755); err != nil {
		return err
	}
	f, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(data, '\n')); err != nil {
		f.Close()
		os.Remove(output)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(output)
		return err
	}
	return nil
}
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
