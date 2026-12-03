package overpass

import (
	"errors"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var ErrCityNetworkAmbiguous = errors.New("по координатам не удалось однозначно определить сеть метро")

type networkIdentity struct {
	wikidata string
	names    []string
}

var languageCode = regexp.MustCompile(`^[a-z]{2,3}(?:-[a-zA-Z0-9]{2,8})*$`)
var wikidataID = regexp.MustCompile(`^Q[1-9][0-9]*$`)

func localizedNames(tags map[string]string, key string) []string {
	var translations []string
	for tag, name := range tags {
		language, localized := strings.CutPrefix(tag, key+":")
		if !localized || !languageCode.MatchString(language) || language == "ref" || language == "id" || language == "url" {
			continue
		}
		if name = strings.TrimSpace(name); name != "" {
			translations = append(translations, name)
		}
	}
	slices.Sort(translations)
	if name := strings.TrimSpace(tags[key]); name != "" {
		return append([]string{name}, translations...)
	}
	return translations
}

func subwayRouteElement(e element) bool {
	return e.Type == "relation" && e.Tags["route"] == "subway"
}

func subwayMasterElement(e element) bool {
	return e.Type == "relation" && e.Tags["type"] == "route_master" && e.Tags["route_master"] == "subway"
}

func subwayNetwork(tags map[string]string) networkIdentity {
	identity := networkIdentity{names: localizedNames(tags, "network")}
	if id := strings.TrimSpace(tags["network:wikidata"]); wikidataID.MatchString(id) {
		identity.wikidata = id
	}
	return identity
}

func (n networkIdentity) key() string {
	if n.wikidata != "" {
		return n.wikidata
	}
	for _, name := range n.names {
		if label := normalizedLabel(name); label != "" {
			return "name:" + label
		}
	}
	return ""
}

func selectBoundedNetwork(elements []element, cityNames []string) ([]element, error) {
	masters := make(map[int64][]networkIdentity)
	for _, e := range elements {
		if !subwayMasterElement(e) {
			continue
		}
		identity := subwayNetwork(e.Tags)
		if identity.key() == "" {
			continue
		}
		for _, member := range e.Members {
			if member.Type == "relation" {
				masters[member.Ref] = append(masters[member.Ref], identity)
			}
		}
	}

	identities := make(map[int64]networkIdentity)
	idsByName := make(map[string]map[string]bool)
	for _, e := range elements {
		if !subwayRouteElement(e) {
			continue
		}
		identity := inheritNetwork(subwayNetwork(e.Tags), masters[e.ID])
		identities[e.ID] = identity
		if identity.wikidata == "" {
			continue
		}
		for _, name := range identity.names {
			key := normalizedLabel(name)
			if idsByName[key] == nil {
				idsByName[key] = make(map[string]bool)
			}
			idsByName[key][identity.wikidata] = true
		}
	}

	cityLabels := make(map[string]bool)
	for _, name := range cityNames {
		if label := cityNetworkLabel(name); label != "" {
			cityLabels[label] = true
		}
	}
	groups := make(map[string]bool)
	matches := make(map[string]bool)
	routeKeys := make(map[int64]string, len(identities))
	for id, identity := range identities {
		key := networkGroupKey(identity, idsByName)
		routeKeys[id] = key
		groups[key] = true
		if key == "" {
			continue
		}
		for _, name := range identity.names {
			if cityLabels[cityNetworkLabel(name)] {
				matches[key] = true
			}
		}
	}
	if len(matches) == 0 && len(groups) == 1 && !groups[""] {
		matches = groups
	}
	if len(matches) != 1 {
		if len(groups) == 1 && groups[""] && connectedUnnamedNetwork(elements) {
			return elements, nil
		}
		return nil, ErrCityNetworkAmbiguous
	}
	retainedMasters := make(map[int64]bool)
	for _, e := range elements {
		if !subwayMasterElement(e) {
			continue
		}
		for _, member := range e.Members {
			if member.Type == "relation" && matches[routeKeys[member.Ref]] {
				retainedMasters[e.ID] = true
				break
			}
		}
	}
	result := make([]element, 0, len(elements))
	for _, e := range elements {
		if subwayRouteElement(e) {
			key := routeKeys[e.ID]
			if !matches[key] {
				continue
			}
			if wikidataID.MatchString(key) && e.Tags["network:wikidata"] != key {
				e.Tags = maps.Clone(e.Tags)
				e.Tags["network:wikidata"] = key
			}
		}
		if subwayMasterElement(e) && !retainedMasters[e.ID] {
			continue
		}
		result = append(result, e)
	}
	return result, nil
}

func connectedUnnamedNetwork(elements []element) bool {
	resolver := newStationResolver(parseStations(elements), elements)
	var routes [][]importedStation
	for _, e := range elements {
		if subwayRouteElement(e) {
			stations := resolver.routeStations(e)
			if len(stations) < 2 {
				return false
			}
			routes = append(routes, stations)
		}
	}
	if len(routes) == 0 {
		return false
	}
	seen := map[int]bool{0: true}
	queue := []int{0}
	for len(queue) > 0 {
		i := queue[0]
		queue = queue[1:]
		for j := range routes {
			if seen[j] {
				continue
			}
			connected := false
			for _, a := range routes[i] {
				for _, b := range routes[j] {
					if a.osmID == b.osmID || (sharesStationName(stopNameKeys(map[string]string{"name": a.name}), b) && math.Sqrt(squaredGeoDistance(a, b))*math.Pi/180*6371000 <= stationMatchRadiusMeters) {
						connected = true
					}
				}
			}
			if connected {
				seen[j] = true
				queue = append(queue, j)
			}
		}
	}
	return len(seen) == len(routes)
}

func inheritNetwork(identity networkIdentity, masters []networkIdentity) networkIdentity {
	if len(masters) == 0 {
		return identity
	}
	master := masters[0]
	for _, other := range masters[1:] {
		if master.key() != other.key() {
			return identity
		}
	}
	if identity.key() == "" {
		return master
	}
	if (identity.wikidata != "" && identity.wikidata == master.wikidata) ||
		(identity.wikidata == "" && shareNetworkName(identity, master)) {
		identity.wikidata = master.wikidata
		identity.names = append(identity.names, master.names...)
	}
	return identity
}

func shareNetworkName(a, b networkIdentity) bool {
	for _, aName := range a.names {
		for _, bName := range b.names {
			if normalizedLabel(aName) == normalizedLabel(bName) {
				return true
			}
		}
	}
	return false
}

func networkGroupKey(identity networkIdentity, idsByName map[string]map[string]bool) string {
	if identity.wikidata != "" {
		return identity.wikidata
	}
	var matchedID string
	for _, name := range identity.names {
		for id := range idsByName[normalizedLabel(name)] {
			if matchedID != "" && matchedID != id {
				return ""
			}
			matchedID = id
		}
	}
	if matchedID != "" {
		return matchedID
	}
	return identity.key()
}

func normalizedLabel(value string) string {
	var label strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(value)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			label.WriteRune(r)
		case !unicode.Is(unicode.Mn, r):
			label.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(label.String()), " ")
}

var transitLabels = []string{
	"metro de la", "metro de", "metro do", "metro da", "metro del", "metro di", "metro",
	"metropolitan railway", "underground", "subway", "u bahn", "метрополитен", "метро", "city of",
}

func cityNetworkLabel(name string) string {
	label := normalizedLabel(name)
	for _, word := range transitLabels {
		label = strings.TrimPrefix(label, word+" ")
		label = strings.TrimSuffix(label, " "+word)
	}
	for _, suffix := range []string{"軌道交通", "轨道交通", "地鐵", "地铁", "市"} {
		label = strings.TrimSpace(strings.TrimSuffix(label, suffix))
	}
	return label
}
