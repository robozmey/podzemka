package overpass

import (
	"log"
	"math"
	"strings"
)

const stationMatchRadiusMeters = 300.0

type routeStopKey struct {
	routeID int64
	nodeID  int64
}

type stationMatch struct {
	station importedStation
	found   bool
}

type stationResolver struct {
	stations     []importedStation
	byID         map[int64]importedStation
	nodes        map[int64]element
	ways         map[int64][]int64
	linked       map[int64]map[int64]bool
	lineKeys     map[int64]string
	lineStations map[string]map[int64]bool
	matches      map[routeStopKey]stationMatch
}

func newStationResolver(stations []importedStation, elements []element) *stationResolver {
	r := &stationResolver{
		stations:     stations,
		byID:         make(map[int64]importedStation),
		nodes:        make(map[int64]element),
		ways:         make(map[int64][]int64),
		linked:       make(map[int64]map[int64]bool),
		lineKeys:     make(map[int64]string),
		lineStations: make(map[string]map[int64]bool),
		matches:      make(map[routeStopKey]stationMatch),
	}
	for _, station := range stations {
		r.byID[station.osmID] = station
	}
	masters := make(map[int64]element)
	for _, item := range elements {
		if item.Type == "node" {
			r.nodes[item.ID] = item
		}
		if item.Type == "way" {
			r.ways[item.ID] = append([]int64(nil), item.Nodes...)
		}
		if item.Type != "relation" || item.Tags["type"] != "route_master" || item.Tags["route_master"] != "subway" {
			continue
		}
		for _, member := range item.Members {
			if member.Type == "relation" {
				previous, exists := masters[member.Ref]
				if !exists || item.ID < previous.ID {
					masters[member.Ref] = item
				}
			}
		}
	}
	for _, area := range elements {
		if area.Type != "relation" || area.Tags["public_transport"] != "stop_area" {
			continue
		}
		var stationIDs []int64
		if _, ok := r.byID[-area.ID]; ok {
			stationIDs = append(stationIDs, -area.ID)
		}
		for _, member := range area.Members {
			if _, ok := r.byID[member.Ref]; member.Type == "node" && ok {
				stationIDs = append(stationIDs, member.Ref)
			}
		}
		for _, member := range area.Members {
			if member.Type != "node" || len(stationIDs) == 0 {
				continue
			}
			if r.linked[member.Ref] == nil {
				r.linked[member.Ref] = make(map[int64]bool)
			}
			for _, id := range stationIDs {
				r.linked[member.Ref][id] = true
			}
		}
	}
	for _, route := range elements {
		if route.Type != "relation" || route.Tags["route"] != "subway" {
			continue
		}
		key := routeLineKey(route, masters[route.ID])
		r.lineKeys[route.ID] = key
		if r.lineStations[key] == nil {
			r.lineStations[key] = make(map[int64]bool)
		}
		for _, member := range route.Members {
			if !isRouteStop(member) {
				continue
			}
			if _, ok := r.byID[member.Ref]; ok {
				r.lineStations[key][member.Ref] = true
			} else if linked := r.linked[member.Ref]; len(linked) == 1 {
				for id := range linked {
					r.lineStations[key][id] = true
				}
			}
		}
	}
	return r
}

func isRouteStop(member relationMember) bool {
	return member.Type == "node" && (member.Role == "" || member.Role == "stop" ||
		member.Role == "stop_entry_only" || member.Role == "stop_exit_only")
}

func (r *stationResolver) resolve(routeID, nodeID int64) (importedStation, bool) {
	key := routeStopKey{routeID: routeID, nodeID: nodeID}
	if match, cached := r.matches[key]; cached {
		return match.station, match.found
	}
	station, found := r.match(routeID, nodeID)
	r.matches[key] = stationMatch{station: station, found: found}
	if !found {
		log.Printf("OSM route %d: stop node %d has no unambiguous station match", routeID, nodeID)
	}
	return station, found
}

func (r *stationResolver) match(routeID, nodeID int64) (importedStation, bool) {
	if station, ok := r.byID[nodeID]; ok {
		return station, true
	}
	linked := r.linked[nodeID]
	if len(linked) == 1 {
		for id := range linked {
			return r.byID[id], true
		}
	}
	node, exists := r.nodes[nodeID]
	if !exists {
		return importedStation{}, false
	}
	names := stopNameKeys(node.Tags)
	var candidates []importedStation
	for _, station := range r.stations {
		if len(linked) > 0 {
			if !linked[station.osmID] {
				continue
			}
		} else {
			if !sharesStationName(names, station) {
				continue
			}
			point := importedStation{lat: node.Lat, lon: node.Lon}
			meters := math.Sqrt(squaredGeoDistance(point, station)) * math.Pi / 180 * 6371000
			if meters > stationMatchRadiusMeters {
				continue
			}
		}
		candidates = append(candidates, station)
	}
	if len(candidates) == 1 {
		return candidates[0], true
	}
	var anchored []importedStation
	for _, station := range candidates {
		if r.lineStations[r.lineKeys[routeID]][station.osmID] {
			anchored = append(anchored, station)
		}
	}
	if len(anchored) == 1 {
		return anchored[0], true
	}
	return importedStation{}, false
}

func stationNameKey(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

func stopNameKeys(tags map[string]string) map[string]bool {
	names := make(map[string]bool)
	for _, value := range stationAliases(tags) {
		for _, name := range strings.Split(value, ";") {
			if normalized := stationNameKey(name); normalized != "" {
				names[normalized] = true
			}
		}
	}
	return names
}

func stationAliases(tags map[string]string) []string {
	var names []string
	for _, key := range []string{"name", "official_name", "alt_name", "int_name"} {
		names = append(names, localizedNames(tags, key)...)
	}
	return names
}

func addStopAreaStations(stations map[int64]importedStation, elements []element) {
	nodes := make(map[int64]element)
	subwayStops := make(map[int64]bool)
	for _, e := range elements {
		if e.Type == "node" {
			nodes[e.ID] = e
		}
		if e.Type == "relation" && e.Tags["route"] == "subway" {
			for _, member := range e.Members {
				if isRouteStop(member) {
					subwayStops[member.Ref] = true
				}
			}
		}
	}
	for _, area := range elements {
		if area.Type != "relation" || area.Tags["public_transport"] != "stop_area" {
			continue
		}
		var stops []element
		hasStation := false
		for _, member := range area.Members {
			if member.Type != "node" {
				continue
			}
			if _, ok := stations[member.Ref]; ok {
				hasStation = true
			}
			node, ok := nodes[member.Ref]
			if ok && (node.Tags["subway"] == "yes" || subwayStops[node.ID]) && (node.Tags["public_transport"] == "stop_position" || node.Tags["railway"] == "stop") {
				stops = append(stops, node)
			}
		}
		if hasStation || len(stops) == 0 {
			continue
		}
		name := firstStationName(area.Tags, "name:ru", "name:en", "int_name", "name")
		if name == "" {
			continue
		}
		wikidataID := parseWikidataID(area.Tags["wikidata"])
		station := importedStation{
			osmID:      -area.ID,
			name:       name,
			wikidataID: wikidataID,
			aliases:    stationAliases(area.Tags),
			year:       parseYear(area.Tags["start_date"]),
		}
		for _, stop := range stops {
			station.lat += stop.Lat / float64(len(stops))
			station.lon += stop.Lon / float64(len(stops))
		}
		stations[station.osmID] = station
	}
}

func sharesStationName(names map[string]bool, station importedStation) bool {
	for _, value := range append([]string{station.name}, station.aliases...) {
		for _, name := range strings.Split(value, ";") {
			if names[stationNameKey(name)] {
				return true
			}
		}
	}
	return false
}

func (r *stationResolver) routeStations(route element) []importedStation {
	seen := make(map[int64]bool)
	ordered := make([]importedStation, 0)
	for _, nodeID := range r.routeStopIDs(route) {
		station, ok := r.resolve(route.ID, nodeID)
		if ok && !seen[station.osmID] {
			seen[station.osmID] = true
			ordered = append(ordered, station)
		}
	}
	return ordered
}

func (r *stationResolver) routeStopIDs(route element) []int64 {
	ids := make([]int64, 0)
	for _, member := range route.Members {
		if member.Type == "node" && (member.Role == "" || member.Role == "stop" || member.Role == "stop_entry_only" || member.Role == "stop_exit_only") {
			ids = append(ids, member.Ref)
		}
	}
	if len(ids) > 0 {
		return ids
	}
	for _, member := range route.Members {
		if member.Type != "way" || strings.HasPrefix(member.Role, "platform") {
			continue
		}
		for _, id := range r.ways[member.Ref] {
			node := r.nodes[id]
			_, station := r.byID[id]
			if station || len(r.linked[id]) > 0 || node.Tags["public_transport"] == "stop_position" || node.Tags["railway"] == "stop" || node.Tags["railway"] == "station" {
				if len(ids) == 0 || ids[len(ids)-1] != id {
					ids = append(ids, id)
				}
			}
		}
	}
	return ids
}
