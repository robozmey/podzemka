package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/robozmey/podzemka/backend/internal/domain"
)

func TestCreateCannotBypassRoutePreparation(t *testing.T) {
	repo := &fakeRepository{}
	called := false
	app := application{repo: repo, enrichRoutes: func(_ context.Context, _ string, c domain.MetroContent) (domain.MetroContent, error) {
		called = true
		return c, errors.New("OSM unavailable")
	}}
	request := httptest.NewRequest(http.MethodPost, "/api/cities", strings.NewReader(`{"name":"City","slug":"city","stations":[{"id":1,"name":"A"},{"id":2,"name":"B"}],"lines":[{"id":1,"name":"Line","color":"#123456","stations":[1,2]}]}`))
	response := httptest.NewRecorder()
	app.createCityHandler(response, request)
	if response.Code != http.StatusUnprocessableEntity || !called || len(repo.saved) != 0 {
		t.Fatalf("status=%d called=%v saved=%d", response.Code, called, len(repo.saved))
	}
}
