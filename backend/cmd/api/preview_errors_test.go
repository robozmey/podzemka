package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/robozmey/podzemka/backend/internal/domain"
	"github.com/robozmey/podzemka/backend/internal/overpass"
)

func TestPreviewReportsRouteFailureInsteadOfServiceOutage(t *testing.T) {
	app := application{
		repo: &fakeRepository{},
		previewCity: func(context.Context, string) (domain.MetroContent, error) {
			return domain.MetroContent{}, fmt.Errorf("%w: unresolved stop 123", overpass.ErrCityRoutesInvalid)
		},
	}
	request := httptest.NewRequest(http.MethodPost, "/api/admin/cities/preview", strings.NewReader(`{"name":"Beijing"}`))
	response := httptest.NewRecorder()
	app.previewCityHandler(response, request)
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "unresolved stop 123") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}
