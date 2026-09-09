package orders

import (
	"errors"
	"testing"
	"time"
)

func TestCalculateIndividualDeliveryDateUsesNextZurichCivilDay(t *testing.T) {
	location := mustDeliveryLocation(t, "Europe/Zurich")
	for _, test := range []struct {
		name string
		now  time.Time
		want string
	}{
		{"ordinary", time.Date(2026, 9, 7, 22, 30, 0, 0, time.UTC), "2026-09-09"},
		{"month", time.Date(2026, 1, 31, 12, 0, 0, 0, location), "2026-02-01"},
		{"year", time.Date(2026, 12, 31, 12, 0, 0, 0, location), "2027-01-01"},
		{"spring_dst", time.Date(2026, 3, 28, 12, 0, 0, 0, location), "2026-03-29"},
		{"autumn_dst", time.Date(2026, 10, 24, 12, 0, 0, 0, location), "2026-10-25"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := CalculateIndividualDeliveryDate(test.now)
			if err != nil {
				t.Fatal(err)
			}
			if got.Format("2006-01-02") != test.want || got.Location().String() != "Europe/Zurich" || got.Hour() != 0 {
				t.Fatalf("date=%s (%s), attendue=%s à minuit Europe/Zurich", got, got.Location(), test.want)
			}
		})
	}
}

func TestCalculateCompanyDeliveryDateCutoffAndStrictFuture(t *testing.T) {
	configuration := deliveryTestConfiguration(t)
	location := mustDeliveryLocation(t, configuration.Timezone)
	for _, test := range []struct {
		name string
		now  time.Time
		want string
	}{
		{"before_cutoff", time.Date(2026, 9, 7, 9, 59, 59, 999999000, location), "2026-09-08"},
		{"at_cutoff", time.Date(2026, 9, 7, 10, 0, 0, 0, location), "2026-09-10"},
		{"after_cutoff", time.Date(2026, 9, 7, 10, 0, 0, 1000, location), "2026-09-10"},
		{"active_day_is_still_future", time.Date(2026, 9, 8, 9, 0, 0, 0, location), "2026-09-10"},
		{"day_before_active", time.Date(2026, 9, 9, 9, 0, 0, 0, location), "2026-09-10"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := CalculateCompanyDeliveryDate(test.now, configuration)
			if err != nil || got.Format("2006-01-02") != test.want || got.Hour() != 0 {
				t.Fatalf("date=%s err=%v, attendue=%s", got, err, test.want)
			}
		})
	}
}

func TestCalculateCompanyDeliveryDateAppliesExceptionPrecedence(t *testing.T) {
	configuration := deliveryTestConfiguration(t)
	location := mustDeliveryLocation(t, configuration.Timezone)
	configuration.DeliveryDateExceptions = []DeliveryDateException{
		{Date: time.Date(2026, 9, 8, 0, 0, 0, 0, location), Available: false},
		{Date: time.Date(2026, 9, 9, 0, 0, 0, 0, location), Available: true},
		{Date: time.Date(2026, 9, 10, 0, 0, 0, 0, location), Available: false},
	}
	got, err := CalculateCompanyDeliveryDate(time.Date(2026, 9, 7, 9, 0, 0, 0, location), configuration)
	if err != nil || got.Format("2006-01-02") != "2026-09-09" {
		t.Fatalf("priorité des exceptions: date=%s err=%v", got, err)
	}
}

func TestCalculateCompanyDeliveryDateUsesWeekdaysWithoutExceptions(t *testing.T) {
	configuration := deliveryTestConfiguration(t)
	location := mustDeliveryLocation(t, configuration.Timezone)
	for _, test := range []struct {
		name       string
		exceptions []DeliveryDateException
		want       string
	}{
		{"active weekday", nil, "2026-09-08"},
		{"inactive weekday", []DeliveryDateException{{Date: time.Date(2026, 9, 8, 0, 0, 0, 0, location), Available: false}}, "2026-09-10"},
		{"successive unavailable dates", []DeliveryDateException{
			{Date: time.Date(2026, 9, 8, 0, 0, 0, 0, location), Available: false},
			{Date: time.Date(2026, 9, 10, 0, 0, 0, 0, location), Available: false},
		}, "2026-09-15"},
	} {
		t.Run(test.name, func(t *testing.T) {
			configuration.DeliveryDateExceptions = test.exceptions
			got, err := CalculateCompanyDeliveryDate(time.Date(2026, 9, 7, 9, 0, 0, 0, location), configuration)
			if err != nil || got.Format("2006-01-02") != test.want {
				t.Fatalf("date=%s err=%v, attendue=%s", got, err, test.want)
			}
		})
	}
}

func TestCalculateCompanyDeliveryDatePreservesCutoffSearchStart(t *testing.T) {
	configuration := deliveryTestConfiguration(t)
	location := mustDeliveryLocation(t, configuration.Timezone)
	configuration.DeliveryDateExceptions = []DeliveryDateException{
		{Date: time.Date(2026, 9, 8, 0, 0, 0, 0, location), Available: true},
		{Date: time.Date(2026, 9, 9, 0, 0, 0, 0, location), Available: true},
	}
	got, err := CalculateCompanyDeliveryDate(time.Date(2026, 9, 7, 10, 0, 0, 0, location), configuration)
	if err != nil || got.Format("2006-01-02") != "2026-09-09" {
		t.Fatalf("cut-off: date=%s err=%v", got, err)
	}
}

func TestCalculateCompanyDeliveryDateKeepsCivilExceptionDatesAcrossDST(t *testing.T) {
	configuration := deliveryTestConfiguration(t)
	location := mustDeliveryLocation(t, configuration.Timezone)
	configuration.DeliveryDateExceptions = []DeliveryDateException{
		{Date: time.Date(2026, 3, 29, 0, 0, 0, 0, location), Available: true},
	}
	got, err := CalculateCompanyDeliveryDate(time.Date(2026, 3, 28, 9, 0, 0, 0, location), configuration)
	if err != nil || got.Format("2006-01-02") != "2026-03-29" {
		t.Fatalf("DST: date=%s err=%v", got, err)
	}
}

func TestCalculateCompanyDeliveryDateRejectsInvalidConfiguration(t *testing.T) {
	valid := deliveryTestConfiguration(t)
	tests := []struct {
		name   string
		change func(*DeliveryConfiguration)
	}{
		{"timezone", func(configuration *DeliveryConfiguration) { configuration.Timezone = "Invalid/Timezone" }},
		{"no_active_day", func(configuration *DeliveryConfiguration) { configuration.ActiveWeekdays = [7]bool{} }},
		{"negative_cutoff", func(configuration *DeliveryConfiguration) {
			configuration.CompanyOrderCutoff.microsecondsSinceMidnight = -1
		}},
		{"cutoff_after_day", func(configuration *DeliveryConfiguration) {
			configuration.CompanyOrderCutoff.microsecondsSinceMidnight = 24 * 60 * 60 * microsecondsPerSecond
		}},
		{"duplicate_exception", func(configuration *DeliveryConfiguration) {
			location := mustDeliveryLocation(t, configuration.Timezone)
			date := time.Date(2026, 9, 8, 0, 0, 0, 0, location)
			configuration.DeliveryDateExceptions = []DeliveryDateException{{Date: date}, {Date: date, Available: true}}
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			configuration := valid
			test.change(&configuration)
			_, err := CalculateCompanyDeliveryDate(time.Now(), configuration)
			if !errors.Is(err, ErrInvalidDeliveryConfiguration) {
				t.Fatalf("erreur=%v", err)
			}
		})
	}
}

func deliveryTestConfiguration(t *testing.T) DeliveryConfiguration {
	t.Helper()
	cutoff, err := parseLocalTime("10:00:00")
	if err != nil {
		t.Fatal(err)
	}
	configuration := DeliveryConfiguration{Timezone: "Europe/Zurich", CompanyOrderCutoff: cutoff}
	configuration.ActiveWeekdays[1] = true // mardi
	configuration.ActiveWeekdays[3] = true // jeudi
	return configuration
}

func mustDeliveryLocation(t *testing.T, name string) *time.Location {
	t.Helper()
	location, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return location
}
