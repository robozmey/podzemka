package overpass

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/robozmey/podzemka/backend/internal/domain"
	"golang.org/x/text/unicode/norm"
)

func EnrichContentEdges(ctx context.Context, cityName string, content domain.MetroContent) (domain.MetroContent, error) {
	if strings.TrimSpace(cityName) == "" {
		return content, fmt.Errorf("city name is required")
	}
	if _, err := expectedLineRefs(content.Lines); err != nil {
		return content, err
	}
	if !hasCoordinates(content.Stations) {
		return content, fmt.Errorf("station coordinates are required for matching OSM routes")
	}
	routed, err := fetchUploadedRoutes(ctx, content)
	if err != nil {
		return content, err
	}
	return enrichFromRoutes(content, routed)
}

var legacyRef = regexp.MustCompile(`(?i)^(?:[a-z]{0,2}[0-9]{1,2}[a-z]?|[a-z]{1,2})$`)
var refSeparator = regexp.MustCompile(`(?i)\s*(?:/|&|,|\band\b)\s*`)
var lineWord = regexp.MustCompile(`(?i)\blines?\b`)

func expectedLineRefs(lines []domain.MetroLine) (map[string][]int, error) {
	sets := make(map[string]map[int]bool)
	for _, line := range lines {
		label := strings.TrimSpace(line.Ref)
		explicit := label != ""
		if label == "" {
			label = strings.SplitN(line.Name, " (", 2)[0]
			if i := strings.LastIndex(label, " - "); i >= 0 {
				label = label[i+3:]
			}
			label = strings.TrimSpace(lineWord.ReplaceAllString(label, ""))
		}
		parts := refSeparator.Split(label, -1)
		for _, part := range parts {
			ref := strings.ToUpper(strings.TrimSpace(part))
			if ref == "" || (!explicit && !legacyRef.MatchString(ref)) {
				return nil, fmt.Errorf("line %d (%s): explicit ref is required; cannot infer line identity", line.ID, line.Name)
			}
			if sets[ref] == nil {
				sets[ref] = make(map[int]bool)
			}
			for _, id := range line.Stations {
				sets[ref][id] = true
			}
		}
	}
	result := make(map[string][]int)
	for ref, ids := range sets {
		for id := range ids {
			result[ref] = append(result[ref], id)
		}
		sort.Ints(result[ref])
	}
	return result, nil
}

func enrichFromRoutes(content, routed domain.MetroContent) (domain.MetroContent, error) {
	expected, err := expectedLineRefs(content.Lines)
	if err != nil {
		return content, err
	}
	refs := make([]string, 0, len(expected))
	for ref := range expected {
		refs = append(refs, ref)
	}
	sort.Strings(refs)
	result := content
	result.Lines = make([]domain.MetroLine, 0, len(refs))
	for _, ref := range refs {
		var routes []domain.MetroLine
		for _, route := range routed.Lines {
			if strings.EqualFold(strings.TrimSpace(route.Ref), ref) {
				routes = append(routes, route)
			}
		}
		if len(routes) != 1 {
			return content, fmt.Errorf("line %s: expected exactly one matching subway line, found %d", ref, len(routes))
		}
		route := routes[0]
		allowed := make(map[int]bool)
		for _, id := range expected[ref] {
			allowed[id] = true
		}
		var uploaded, candidates []domain.Station
		for _, s := range content.Stations {
			if allowed[s.ID] {
				uploaded = append(uploaded, s)
			}
		}
		routeIDs := make(map[int]bool)
		for _, id := range route.Stations {
			routeIDs[id] = true
		}
		for _, s := range routed.Stations {
			if routeIDs[s.ID] {
				candidates = append(candidates, s)
			}
		}
		mapping, err := matchStations(uploaded, candidates)
		if err != nil {
			return content, fmt.Errorf("line %s: %w", ref, err)
		}
		matched := make(map[int]bool)
		for _, id := range mapping {
			matched[id] = true
		}
		var missing []string
		for _, s := range uploaded {
			if !matched[s.ID] {
				missing = append(missing, fmt.Sprintf("%d %s", s.ID, s.Name))
			}
		}
		if len(missing) > 0 {
			return content, fmt.Errorf("line %s: stations could not be matched by name and location: %s", ref, strings.Join(missing, "; "))
		}
		edges := make([][2]int, 0)
		seen := make(map[[2]int]bool)
		for _, edge := range route.Edges {
			from, fromOK := mapping[edge[0]]
			to, toOK := mapping[edge[1]]
			if !fromOK || !toOK || from == to {
				continue
			}
			if from > to {
				from, to = to, from
			}
			pair := [2]int{from, to}
			if !seen[pair] {
				seen[pair] = true
				edges = append(edges, pair)
			}
		}
		result.Lines = append(result.Lines, domain.MetroLine{ID: len(result.Lines) + 1, Ref: ref, Name: route.Name, Color: route.Color, Stations: expected[ref], Edges: edges})
	}
	if err := result.Validate(); err != nil {
		return content, err
	}
	if err := result.ValidateConnections(); err != nil {
		return content, fmt.Errorf("incomplete subway topology: %w", err)
	}
	return result, nil
}

func hasCoordinates(stations []domain.Station) bool {
	for _, s := range stations {
		if s.Latitude != nil && s.Longitude != nil {
			return true
		}
	}
	return false
}

func stationIdentity(name string) string {
	name = strings.TrimSpace(strings.SplitN(name, " (", 2)[0])
	words := strings.Fields(name)
	if len(words) > 1 {
		switch strings.ToUpper(words[0]) {
		case "U", "S", "S+U", "U+S":
			words = words[1:]
		}
	}
	name = strings.ReplaceAll(strings.ToLower(strings.Join(words, " ")), "?", "ss")
	var out strings.Builder
	for _, r := range norm.NFD.String(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			out.WriteRune(r)
		}
	}
	return out.String()
}

func stationNames(s domain.Station) map[string]bool {
	result := make(map[string]bool)
	for _, name := range append([]string{s.Name}, s.Aliases...) {
		if key := stationIdentity(name); key != "" {
			result[key] = true
		}
	}
	return result
}

func matchStations(uploaded, routed []domain.Station) (map[int]int, error) {
	result := make(map[int]int)
	for _, source := range routed {
		if source.Latitude == nil || source.Longitude == nil {
			continue
		}
		names := stationNames(source)
		var matches []int
		for _, target := range uploaded {
			if target.Latitude == nil || target.Longitude == nil {
				continue
			}
			sameName := false
			for name := range stationNames(target) {
				if names[name] {
					sameName = true
					break
				}
			}
			if !sameName {
				continue
			}
			lat := (*source.Latitude - *target.Latitude) * 111320
			lon := (*source.Longitude - *target.Longitude) * 111320 * math.Cos((*source.Latitude+*target.Latitude)*math.Pi/360)
			if math.Hypot(lat, lon) <= stationMatchRadiusMeters {
				matches = append(matches, target.ID)
			}
		}
		if len(matches) > 1 {
			return nil, fmt.Errorf("ambiguous station %q: candidates %v; explicit mapping is required", source.Name, matches)
		}
		if len(matches) == 1 {
			result[source.ID] = matches[0]
		}
	}
	return result, nil
}
