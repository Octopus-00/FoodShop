package orders

import "time"

const (
	individualDeliveryTimezone = "Europe/Zurich"
	microsecondsPerSecond      = int64(time.Second / time.Microsecond)
	maxDeliverySearchDays      = 366 * 10
)

// LocalTime représente une heure civile PostgreSQL TIME sans lui attribuer de
// date ni de fuseau. PostgreSQL conserve ici une précision à la microseconde.
type LocalTime struct {
	microsecondsSinceMidnight int64
}

// DeliveryConfiguration est le snapshot étroit requis par le calcul Company.
// ActiveWeekdays utilise les indices ISO 0=lundi ... 6=dimanche. Les fonctions
// de calcul retournent un minuit local dont seule la partie date sera persistée.
type DeliveryConfiguration struct {
	Timezone           string
	CompanyOrderCutoff LocalTime
	ActiveWeekdays     [7]bool
	ClosedDates        []time.Time
}

// CalculateIndividualDeliveryDate retourne le lendemain civil à minuit dans
// Europe/Zurich. AddDate respecte les changements de mois, d'année et de DST.
func CalculateIndividualDeliveryDate(logicalNow time.Time) (time.Time, error) {
	location, err := time.LoadLocation(individualDeliveryTimezone)
	if err != nil {
		return time.Time{}, ErrInvalidDeliveryConfiguration
	}
	today := localDate(logicalNow.In(location))
	return today.AddDate(0, 0, 1), nil
}

// CalculateCompanyDeliveryDate sélectionne le prochain jour de livraison actif
// strictement futur. Une commande au cut-off ou après saute ce premier jour
// actif, puis les exceptions fermées sont exclues.
func CalculateCompanyDeliveryDate(logicalNow time.Time, config DeliveryConfiguration) (time.Time, error) {
	location, err := validateDeliveryConfiguration(config)
	if err != nil {
		return time.Time{}, err
	}
	localNow := logicalNow.In(location)
	today := localDate(localNow)
	skipFirstActive := localTimeMicroseconds(localNow) >= config.CompanyOrderCutoff.microsecondsSinceMidnight
	closed := make(map[civilDate]struct{}, len(config.ClosedDates))
	for _, date := range config.ClosedDates {
		closed[newCivilDate(date.In(location))] = struct{}{}
	}

	for offset := 1; offset <= maxDeliverySearchDays; offset++ {
		candidate := today.AddDate(0, 0, offset)
		if !config.ActiveWeekdays[isoWeekdayIndex(candidate)] {
			continue
		}
		if skipFirstActive {
			skipFirstActive = false
			continue
		}
		if _, unavailable := closed[newCivilDate(candidate)]; unavailable {
			continue
		}
		return candidate, nil
	}
	return time.Time{}, ErrInvalidDeliveryConfiguration
}

func validateDeliveryConfiguration(config DeliveryConfiguration) (*time.Location, error) {
	location, err := time.LoadLocation(config.Timezone)
	if err != nil || config.CompanyOrderCutoff.microsecondsSinceMidnight < 0 ||
		config.CompanyOrderCutoff.microsecondsSinceMidnight >= 24*60*60*microsecondsPerSecond {
		return nil, ErrInvalidDeliveryConfiguration
	}
	for _, active := range config.ActiveWeekdays {
		if active {
			return location, nil
		}
	}
	return nil, ErrInvalidDeliveryConfiguration
}

func localDate(value time.Time) time.Time {
	return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, value.Location())
}

func localTimeMicroseconds(value time.Time) int64 {
	seconds := int64(value.Hour()*60*60 + value.Minute()*60 + value.Second())
	return seconds*microsecondsPerSecond + int64(value.Nanosecond()/int(time.Microsecond))
}

func isoWeekdayIndex(value time.Time) int {
	weekday := int(value.Weekday())
	if weekday == 0 {
		return 6
	}
	return weekday - 1
}

type civilDate struct {
	year  int
	month time.Month
	day   int
}

func newCivilDate(value time.Time) civilDate {
	return civilDate{year: value.Year(), month: value.Month(), day: value.Day()}
}
