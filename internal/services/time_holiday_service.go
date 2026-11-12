package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"windshift/internal/businesstime"
	"windshift/internal/database"
	"windshift/internal/repository"
)

// HolidayCalendarSetting names the system setting that selects which working
// calendar supplies public holidays to time tracking.
const HolidayCalendarSetting = "time.holiday_calendar_name"

// DefaultHolidayCalendarName is used when the setting is not configured.
const DefaultHolidayCalendarName = "GlobalDev VN"

// PublicHoliday is one holiday date within a requested range.
type PublicHoliday struct {
	Date string `json:"date"`
	Name string `json:"name"`
}

// HolidayResult is the holidays of the configured calendar for a range.
type HolidayResult struct {
	CalendarFound bool            `json:"calendar_found"`
	Holidays      []PublicHoliday `json:"holidays"`
}

// TimeHolidayService reads public holidays for time tracking from a named
// working calendar.
type TimeHolidayService struct {
	calendars *repository.SLARepository
	settings  *repository.SystemSettingRepository
}

func NewTimeHolidayService(db database.Database) *TimeHolidayService {
	return &TimeHolidayService{
		calendars: repository.NewSLARepository(db),
		settings:  repository.NewSystemSettingRepository(db),
	}
}

// Between returns holidays on the inclusive civil range [from, to]. Recurring
// holidays are expanded onto every year the range touches. A missing calendar
// is not an error: CalendarFound is false and Holidays is empty.
func (s *TimeHolidayService) Between(ctx context.Context, from, to time.Time) (*HolidayResult, error) {
	name := DefaultHolidayCalendarName
	if value, ok, err := s.settings.GetValue(HolidayCalendarSetting); err != nil {
		return nil, err
	} else if ok && strings.TrimSpace(value) != "" {
		name = strings.TrimSpace(value)
	}
	calendar, err := s.calendars.GetCalendarByName(ctx, name)
	if errors.Is(err, repository.ErrNotFound) {
		return &HolidayResult{Holidays: []PublicHoliday{}}, nil
	}
	if err != nil {
		return nil, err
	}
	var holidays []businesstime.Holiday
	if err := json.Unmarshal(calendar.Holidays, &holidays); err != nil {
		return nil, fmt.Errorf("decode holidays of calendar %q: %w", name, err)
	}
	return &HolidayResult{CalendarFound: true, Holidays: ExpandHolidays(holidays, from, to)}, nil
}

// ExpandHolidays lists the holidays that fall on the inclusive civil range
// [from, to] (only the date part of each bound is used), ordered by date.
// Entries that cannot be parsed are skipped. A date is listed once.
func ExpandHolidays(holidays []businesstime.Holiday, from, to time.Time) []PublicHoliday {
	start := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	end := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC)
	seen := map[string]bool{}
	result := []PublicHoliday{}
	add := func(day time.Time, name string) {
		if day.Before(start) || day.After(end) {
			return
		}
		key := day.Format(time.DateOnly)
		if seen[key] {
			return
		}
		seen[key] = true
		result = append(result, PublicHoliday{Date: key, Name: name})
	}
	for _, holiday := range holidays {
		if !holiday.Recurring {
			day, err := time.Parse(time.DateOnly, strings.TrimSpace(holiday.Date))
			if err == nil {
				add(day, holiday.Name)
			}
			continue
		}
		month, dayOfMonth, ok := recurringMonthDay(holiday)
		if !ok {
			continue
		}
		for year := start.Year(); year <= end.Year(); year++ {
			day := time.Date(year, month, dayOfMonth, 0, 0, 0, 0, time.UTC)
			if day.Month() != month { // Feb 29 in a non-leap year
				continue
			}
			add(day, holiday.Name)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Date < result[j].Date })
	return result
}

func recurringMonthDay(holiday businesstime.Holiday) (time.Month, int, bool) {
	value := strings.TrimSpace(holiday.MonthDay)
	if value != "" {
		parsed, err := time.Parse("01-02", value)
		if err != nil {
			return 0, 0, false
		}
		return parsed.Month(), parsed.Day(), true
	}
	parsed, err := time.Parse(time.DateOnly, strings.TrimSpace(holiday.Date))
	if err != nil {
		return 0, 0, false
	}
	return parsed.Month(), parsed.Day(), true
}
