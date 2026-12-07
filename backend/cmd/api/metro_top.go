package main

import (
	"context"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/robozmey/podzemka/backend/internal/domain"
)

func (app application) metroTopHandler(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	options := domain.MetroTopOptions{Sort: "stations", Limit: 50}
	options.Search = strings.TrimSpace(query.Get("search"))
	if query.Has("sort") {
		options.Sort = query.Get("sort")
	}
	if options.Sort != "stations" && options.Sort != "lines" && options.Sort != "name" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "sort: допустимы stations, lines, name"})
		return
	}
	if query.Has("direction") {
		options.Direction = query.Get("direction")
		if options.Direction != "asc" && options.Direction != "desc" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "direction: допустимы asc, desc"})
			return
		}
	}
	for _, param := range []struct {
		name     string
		target   *int
		min, max int
	}{
		{"min_stations", &options.MinStations, 0, 0},
		{"limit", &options.Limit, 1, 100},
		{"offset", &options.Offset, 0, 0},
	} {
		if !query.Has(param.name) {
			continue
		}
		value, err := strconv.Atoi(query.Get(param.name))
		if err != nil || value < param.min || (param.max > 0 && value > param.max) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Некорректный параметр " + param.name})
			return
		}
		*param.target = value
	}
	if query.Has("max_stations") {
		value, err := strconv.Atoi(query.Get("max_stations"))
		if err != nil || value < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Некорректный параметр max_stations"})
			return
		}
		if options.MinStations > value {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "min_stations не должен превышать max_stations"})
			return
		}
		options.MaxStations = &value
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	result, err := app.repo.ListMetroTop(ctx, options)
	if err != nil {
		log.Printf("list metro top: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Не удалось загрузить рейтинг метро"})
		return
	}
	writeJSON(w, http.StatusOK, result)
}
