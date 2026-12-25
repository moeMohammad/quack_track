package calendar

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"quacktrack/backend/internal/library"
)

var icsTextEscaper = strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`, "\r", `\n`)

const (
	dateFormat    = "20060102"
	dateTimeUTC   = "20060102T150405Z"
	maxLineOctets = 75
)

// BuildICS renders an RFC 5545 calendar. TMDB gives air dates without times, so
// episodes are all-day events, and they're marked transparent so they don't show
// as busy. UIDs stay stable so a refresh updates an event instead of adding one,
// and DTSTAMP holds only the day so an unchanged feed keeps its ETag.
func BuildICS(episodes []library.AiringSoonResponse, siteURL string, now time.Time) string {
	var builder strings.Builder
	writeLine := func(line string) {
		builder.WriteString(foldLine(line))
		builder.WriteString("\r\n")
	}
	writeLine("BEGIN:VCALENDAR")
	writeLine("VERSION:2.0")
	writeLine("PRODID:-//QuackTrack//Airing Soon//EN")
	writeLine("CALSCALE:GREGORIAN")
	writeLine("METHOD:PUBLISH")
	writeLine("X-WR-CALNAME:QuackTrack airing soon")
	writeLine("REFRESH-INTERVAL;VALUE=DURATION:PT6H")
	writeLine("X-PUBLISHED-TTL:PT6H")
	dtStamp := now.UTC().Truncate(24 * time.Hour).Format(dateTimeUTC)
	for _, episode := range episodes {
		date, ok := parseAirDate(episode.AirDate)
		if !ok {
			continue
		}
		code := fmt.Sprintf("S%02dE%02d", episode.SeasonNumber, episode.EpisodeNumber)
		writeLine("BEGIN:VEVENT")
		writeLine(fmt.Sprintf("UID:%d-%s@quacktrack.tv", episode.TMDBID, strings.ToLower(code)))
		writeLine("DTSTAMP:" + dtStamp)
		writeLine("DTSTART;VALUE=DATE:" + date.Format(dateFormat))
		writeLine("DTEND;VALUE=DATE:" + date.AddDate(0, 0, 1).Format(dateFormat))
		writeLine("SUMMARY:" + icsTextEscaper.Replace(episode.Title+" "+code))
		writeLine(fmt.Sprintf("URL:%s/tv/%d", siteURL, episode.TMDBID))
		writeLine("TRANSP:TRANSPARENT")
		writeLine("END:VEVENT")
	}
	writeLine("END:VCALENDAR")
	return builder.String()
}

func parseAirDate(value *string) (time.Time, bool) {
	if value == nil {
		return time.Time{}, false
	}
	trimmed := strings.TrimSpace(*value)
	if parsed, err := time.Parse(time.DateOnly, trimmed); err == nil {
		return parsed, true
	}
	if parsed, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return parsed.UTC(), true
	}
	return time.Time{}, false
}

// foldLine splits long lines by octets, as RFC 5545 requires, without cutting
// through a multi-byte character.
func foldLine(line string) string {
	if len(line) <= maxLineOctets {
		return line
	}
	var builder strings.Builder
	builder.Grow(len(line) + 8)
	lineOctets := 0
	for _, character := range line {
		size := utf8.RuneLen(character)
		if lineOctets+size > maxLineOctets {
			builder.WriteString("\r\n ")
			lineOctets = 1
		}
		builder.WriteRune(character)
		lineOctets += size
	}
	return builder.String()
}
