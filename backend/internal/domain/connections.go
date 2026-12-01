package domain

import "fmt"

func (s MetroContent) ValidateConnections() error {
	if len(s.Stations) == 0 || len(s.Lines) == 0 {
		return fmt.Errorf("schema must contain stations and lines")
	}
	used := make(map[int]bool)
	for _, line := range s.Lines {
		if len(line.Stations) >= 2 && len(line.Edges) == 0 {
			return fmt.Errorf("line %d (%s) has no verified connections", line.ID, line.Name)
		}
		if len(line.Stations) == 0 {
			return fmt.Errorf("line %d (%s) is empty", line.ID, line.Name)
		}
		neighbors := make(map[int][]int)
		for _, edge := range line.Edges {
			neighbors[edge[0]] = append(neighbors[edge[0]], edge[1])
			neighbors[edge[1]] = append(neighbors[edge[1]], edge[0])
		}
		seen := make(map[int]bool)
		queue := []int{line.Stations[0]}
		for len(queue) > 0 {
			id := queue[0]
			queue = queue[1:]
			if seen[id] {
				continue
			}
			seen[id] = true
			queue = append(queue, neighbors[id]...)
		}
		var missing []int
		for _, id := range line.Stations {
			used[id] = true
			if !seen[id] {
				missing = append(missing, id)
			}
		}
		if len(missing) > 0 {
			return fmt.Errorf("line %d (%s) has isolated or disconnected stations: %v", line.ID, line.Name, missing)
		}
	}
	var unused []int
	for _, station := range s.Stations {
		if !used[station.ID] {
			unused = append(unused, station.ID)
		}
	}
	if len(unused) > 0 {
		return fmt.Errorf("stations have no verified line membership: %v", unused)
	}
	return nil
}
