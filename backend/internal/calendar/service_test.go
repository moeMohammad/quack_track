package calendar

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"quacktrack/backend/internal/library"
)

type fakeStore struct {
	feeds map[string]string
}

func (s *fakeStore) SaveCalendarFeed(_ context.Context, userID string, tokenHash string, _ time.Time) error {
	if s.feeds == nil {
		s.feeds = map[string]string{}
	}
	s.feeds[userID] = tokenHash
	return nil
}

func (s *fakeStore) DeleteCalendarFeed(_ context.Context, userID string) error {
	delete(s.feeds, userID)
	return nil
}

func (s *fakeStore) FindCalendarFeedCreatedAt(_ context.Context, userID string) (*time.Time, error) {
	if _, ok := s.feeds[userID]; !ok {
		return nil, nil
	}
	created := time.Date(2026, 11, 4, 0, 0, 0, 0, time.UTC)
	return &created, nil
}

func (s *fakeStore) FindCalendarFeedUserID(_ context.Context, tokenHash string) (string, error) {
	for userID, stored := range s.feeds {
		if stored == tokenHash {
			return userID, nil
		}
	}
	return "", ErrFeedNotFound
}

type fakeEpisodes struct {
	users []string
}

func (e *fakeEpisodes) UpcomingEpisodes(_ context.Context, userID string) ([]library.AiringSoonResponse, error) {
	e.users = append(e.users, userID)
	return []library.AiringSoonResponse{episode("Duck Tales", 1, 2, "2026-11-20")}, nil
}

func episode(title string, season int, number int, airDate string) library.AiringSoonResponse {
	return library.AiringSoonResponse{MediaType: "tv", TMDBID: 42, Title: title, SeasonNumber: season, EpisodeNumber: number, AirDate: &airDate}
}

func tokenFromPath(t *testing.T, path string) string {
	t.Helper()
	token, ok := strings.CutPrefix(path, "/api/calendar/")
	if !ok || !strings.HasSuffix(token, ".ics") {
		t.Fatalf("path = %q, want /api/calendar/<token>.ics", path)
	}
	return strings.TrimSuffix(token, ".ics")
}

func TestFeedLinkRendersOwnersEpisodes(t *testing.T) {
	store := &fakeStore{}
	episodes := &fakeEpisodes{}
	service := NewService(store, episodes, "https://quacktrack.tv/")

	link, err := service.CreateLink(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("CreateLink() error = %v", err)
	}
	token := tokenFromPath(t, link.Path)
	if store.feeds["user-1"] == token {
		t.Fatal("stored the raw token, want only its hash")
	}

	body, err := service.Render(context.Background(), token)
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	if len(episodes.users) != 1 || episodes.users[0] != "user-1" {
		t.Fatalf("rendered for %v, want user-1", episodes.users)
	}
	if !strings.Contains(body, "SUMMARY:Duck Tales S01E02\r\n") {
		t.Fatalf("body = %q, want the episode", body)
	}
	if !strings.Contains(body, "URL:https://quacktrack.tv/tv/42\r\n") {
		t.Fatalf("body = %q, want a link without a double slash", body)
	}
}

func TestNewLinkRevokesThePreviousOne(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store, &fakeEpisodes{}, "https://quacktrack.tv")
	first, _ := service.CreateLink(context.Background(), "user-1")
	if _, err := service.CreateLink(context.Background(), "user-1"); err != nil {
		t.Fatalf("CreateLink() error = %v", err)
	}

	_, err := service.Render(context.Background(), tokenFromPath(t, first.Path))

	if !errors.Is(err, ErrFeedNotFound) {
		t.Fatalf("Render() error = %v, want ErrFeedNotFound", err)
	}
}

func TestDisableStopsTheFeed(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store, &fakeEpisodes{}, "https://quacktrack.tv")
	link, _ := service.CreateLink(context.Background(), "user-1")
	if err := service.Disable(context.Background(), "user-1"); err != nil {
		t.Fatalf("Disable() error = %v", err)
	}

	if _, err := service.Render(context.Background(), tokenFromPath(t, link.Path)); !errors.Is(err, ErrFeedNotFound) {
		t.Fatalf("Render() error = %v, want ErrFeedNotFound", err)
	}
	status, err := service.Status(context.Background(), "user-1")
	if err != nil || status.Enabled {
		t.Fatalf("Status() = %+v, %v, want disabled", status, err)
	}
}

func TestBuildICSFormatsAllDayEvents(t *testing.T) {
	now := time.Date(2026, 11, 4, 9, 30, 0, 0, time.UTC)

	body := BuildICS([]library.AiringSoonResponse{episode("Duck Tales", 2, 13, "2026-12-31")}, "https://quacktrack.tv", now)

	for _, want := range []string{
		"BEGIN:VCALENDAR\r\n",
		"VERSION:2.0\r\n",
		"UID:42-s02e13@quacktrack.tv\r\n",
		"DTSTAMP:20261104T093000Z\r\n",
		"DTSTART;VALUE=DATE:20261231\r\n",
		"DTEND;VALUE=DATE:20270101\r\n",
		"TRANSP:TRANSPARENT\r\n",
		"END:VCALENDAR\r\n",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("body = %q, want %q", body, want)
		}
	}
}

func TestBuildICSEscapesTitles(t *testing.T) {
	body := BuildICS([]library.AiringSoonResponse{episode(`Love, Death; Robots\`, 1, 1, "2026-12-01")}, "https://quacktrack.tv", time.Now())

	if !strings.Contains(body, `SUMMARY:Love\, Death\; Robots\\ S01E01`) {
		t.Fatalf("body = %q, want an escaped title", body)
	}
}

func TestBuildICSSkipsEpisodesWithoutDates(t *testing.T) {
	undated := library.AiringSoonResponse{TMDBID: 42, Title: "Duck Tales", SeasonNumber: 1, EpisodeNumber: 1}
	invalid := episode("Duck Tales", 1, 2, "soon")

	body := BuildICS([]library.AiringSoonResponse{undated, invalid}, "https://quacktrack.tv", time.Now())

	if strings.Contains(body, "BEGIN:VEVENT") {
		t.Fatalf("body = %q, want no events", body)
	}
}

func TestBuildICSFoldsLongLinesByOctets(t *testing.T) {
	title := strings.Repeat("é", 60)

	body := BuildICS([]library.AiringSoonResponse{episode(title, 1, 1, "2026-12-01")}, "https://quacktrack.tv", time.Now())

	for _, line := range strings.Split(body, "\r\n") {
		if len(line) > maxLineOctets {
			t.Fatalf("line has %d octets, want at most %d: %q", len(line), maxLineOctets, line)
		}
	}
	unfolded := strings.ReplaceAll(body, "\r\n ", "")
	if !strings.Contains(unfolded, "SUMMARY:"+title+" S01E01") {
		t.Fatalf("unfolded body lost the title: %q", unfolded)
	}
}
