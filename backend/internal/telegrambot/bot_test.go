package telegrambot

import (
	"strings"
	"testing"
	"time"

	"github.com/robozmey/podzemka/backend/internal/stationwatch"
)

func TestNextRunUsesThreeAMoscowAndAdvancesAfterScheduledTime(t *testing.T) {
	location, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{
			name: "before three",
			now:  time.Date(2026, 12, 24, 2, 59, 0, 0, location),
			want: time.Date(2026, 12, 24, 3, 0, 0, 0, location),
		},
		{
			name: "at three",
			now:  time.Date(2026, 12, 24, 3, 0, 0, 0, location),
			want: time.Date(2026, 12, 25, 3, 0, 0, 0, location),
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := nextRun(test.now, location); !got.Equal(test.want) {
				t.Fatalf("nextRun() = %s, want %s", got, test.want)
			}
		})
	}
}

func TestFormatReportIncludesOnlyCityStationDifferences(t *testing.T) {
	report := stationwatch.CheckReport{
		Cities: []stationwatch.CityReport{
			{Name: "No changes", Status: "checked"},
			{
				Name:             "Казань",
				Status:           "checked",
				AppearedStations: []string{"Новая"},
				MissingStations:  []string{"Старая"},
			},
		},
	}

	messages := formatReport(report)
	if len(messages) != 1 {
		t.Fatalf("messages = %d, want 1: %v", len(messages), messages)
	}
	for _, expected := range []string{"Казань", "+ Появилась в OSM: Новая", "- Не найдена в OSM: Старая"} {
		if !strings.Contains(messages[0], expected) {
			t.Errorf("message %q does not contain %q", messages[0], expected)
		}
	}
	if strings.Contains(messages[0], "No changes") {
		t.Errorf("report includes a city without changes: %q", messages[0])
	}
}
