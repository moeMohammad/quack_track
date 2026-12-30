package catalog

import "quacktrack/backend/internal/paging"

type PagedResponse[T any] = paging.Page[T]

type SearchResult struct {
	ResultType         string   `json:"resultType"`
	ID                 int      `json:"id"`
	MediaType          *string  `json:"mediaType"`
	Title              string   `json:"title"`
	ReleaseYear        *int     `json:"releaseYear"`
	PosterPath         *string  `json:"posterPath"`
	ProfilePath        *string  `json:"profilePath"`
	Rating10           *float64 `json:"rating10"`
	CommunityScore100  *int     `json:"communityScore100"`
	VoteCount          *int     `json:"voteCount"`
	KnownForDepartment *string  `json:"knownForDepartment"`
}

type MediaSummary struct {
	ID                int      `json:"id"`
	MediaType         string   `json:"mediaType"`
	Title             string   `json:"title"`
	ReleaseYear       *int     `json:"releaseYear"`
	PosterPath        *string  `json:"posterPath"`
	BackdropPath      *string  `json:"backdropPath"`
	GenreNames        []string `json:"genreNames"`
	Rating10          *float64 `json:"rating10"`
	CommunityScore100 *int     `json:"communityScore100"`
	VoteCount         *int     `json:"voteCount"`
	MediaVariant      string   `json:"mediaVariant"`
	ParentTitle       *string  `json:"parentTitle"`
}

type MediaDetail struct {
	ID                   int               `json:"id"`
	MediaType            string            `json:"mediaType"`
	Title                string            `json:"title"`
	OriginalTitle        *string           `json:"originalTitle"`
	Overview             *string           `json:"overview"`
	Status               *string           `json:"status"`
	ReleaseDate          *string           `json:"releaseDate"`
	ReleaseYear          *int              `json:"releaseYear"`
	Genres               []string          `json:"genres"`
	Runtime              *int              `json:"runtime"`
	SeasonCount          *int              `json:"seasonCount"`
	EpisodeCount         *int              `json:"episodeCount"`
	NetworkOrStudio      *string           `json:"networkOrStudio"`
	Country              *string           `json:"country"`
	Certification        *string           `json:"certification"`
	PosterPath           *string           `json:"posterPath"`
	BackdropPath         *string           `json:"backdropPath"`
	Rating10             *float64          `json:"rating10"`
	CommunityScore100    *int              `json:"communityScore100"`
	VoteCount            *int              `json:"voteCount"`
	Adult                bool              `json:"-"`
	CommunityRating10    *float64          `json:"communityRating10"`
	CommunityRatingCount int64             `json:"communityRatingCount"`
	Directors            []MediaDirector   `json:"directors"`
	Cast                 []MediaCast       `json:"cast"`
	Tags                 []string          `json:"tags"`
	Seasons              []MediaSeason     `json:"seasons"`
	MediaVariant         string            `json:"mediaVariant"`
	ParentTitle          *string           `json:"parentTitle"`
	Specials             *MediaSeason      `json:"specials"`
	NextMovie            *MediaSummary     `json:"nextMovie"`
	NextEpisodeToAir     *NextEpisodeToAir `json:"nextEpisodeToAir"`
}

type NextEpisodeToAir struct {
	SeasonNumber  int     `json:"seasonNumber"`
	EpisodeNumber int     `json:"episodeNumber"`
	AirDate       *string `json:"airDate,omitempty"`
}

type MediaDirector struct {
	ID          int     `json:"id"`
	Name        string  `json:"name"`
	ProfilePath *string `json:"profilePath"`
}

type MediaCast struct {
	ID          int     `json:"id"`
	Name        string  `json:"name"`
	Character   *string `json:"character"`
	ProfilePath *string `json:"profilePath"`
}

type MediaSeason struct {
	SeasonNumber         int      `json:"seasonNumber"`
	Name                 string   `json:"name"`
	EpisodeCount         int      `json:"episodeCount"`
	PosterPath           *string  `json:"posterPath"`
	Rating10             *float64 `json:"rating10"`
	CommunityRating10    *float64 `json:"communityRating10"`
	CommunityRatingCount int64    `json:"communityRatingCount"`
	AirDate              *string  `json:"airDate"`
}

type SeasonEpisode struct {
	ID            int      `json:"id"`
	EpisodeNumber int      `json:"episodeNumber"`
	Title         string   `json:"title"`
	AirDate       *string  `json:"airDate"`
	Runtime       *int     `json:"runtime"`
	Rating10      *float64 `json:"rating10"`
	StillPath     *string  `json:"stillPath"`
	EpisodeType   *string  `json:"episodeType"`
}

type EpisodeDetail struct {
	ID            int      `json:"id"`
	SeasonNumber  int      `json:"seasonNumber"`
	EpisodeNumber int      `json:"episodeNumber"`
	Title         string   `json:"title"`
	Overview      *string  `json:"overview"`
	AirDate       *string  `json:"airDate"`
	Runtime       *int     `json:"runtime"`
	Rating10      *float64 `json:"rating10"`
	StillPath     *string  `json:"stillPath"`
	EpisodeType   *string  `json:"episodeType"`
}

type PersonDetail struct {
	ID                 int            `json:"id"`
	Name               string         `json:"name"`
	ProfilePath        *string        `json:"profilePath"`
	KnownForDepartment *string        `json:"knownForDepartment"`
	Biography          *string        `json:"biography"`
	CombinedCredits    []PersonCredit `json:"combinedCredits"`
}

type PersonCredit struct {
	ID                int      `json:"id"`
	MediaType         string   `json:"mediaType"`
	Title             string   `json:"title"`
	ReleaseYear       *int     `json:"releaseYear"`
	PosterPath        *string  `json:"posterPath"`
	Rating10          *float64 `json:"rating10"`
	CommunityScore100 *int     `json:"communityScore100"`
}

type MediaArtworkSync struct {
	MediaType    string
	TMDBID       int64
	PosterPath   *string
	BackdropPath *string
}

type StaleMediaRef struct {
	MediaType  string
	TMDBID     int64
	Variant    string
	PosterPath *string
}

type RefreshMediaResult struct {
	Checked       int
	PosterUpdated int
	NotFound      int
	Failed        int
}
