package reviews

import (
	"context"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
	"uuid"

	"quacktrack/backend/internal/catalog"
	"quacktrack/backend/internal/library"
	"quacktrack/backend/internal/paging"
	"quacktrack/backend/internal/timefmt"
)

const maxReviewLength = 5000

type Store interface {
	FindReviewUserByID(context.Context, string) (User, bool, error)
	FindReviewUserByUsername(context.Context, string) (User, bool, error)
	FindMedia(context.Context, string, int64, string) (library.Media, bool, error)
	FindMediaByID(context.Context, string) (library.Media, bool, error)
	SaveMedia(context.Context, library.Media) (library.Media, error)
	FindReviewByID(context.Context, string) (Review, bool, error)
	FindExistingReview(context.Context, string, string, ReviewTarget) (Review, bool, error)
	SaveReview(context.Context, Review) (Review, error)
	ListReviewPageByTarget(ctx context.Context, viewerID *string, media library.Media, target ReviewTarget, sortField string, limit int, offset int) ([]ReviewListRow, int64, error)
	ListReviewPageByUser(ctx context.Context, viewerID *string, author User, limit int, offset int) ([]ReviewListRow, int64, error)
	SetReviewVote(context.Context, string, string, string) error
	ClearReviewVote(context.Context, string, string) error
	ReviewVoteCounts(context.Context, string) (int64, int64, error)
	ViewerVote(context.Context, string, string) (*string, error)
	CreateReviewActivity(context.Context, ReviewActivity) error
}

type Catalog interface {
	MediaMetadata(context.Context, string, int) (catalog.MediaDetail, error)
	SpecialsDetail(context.Context, int) (catalog.MediaDetail, error)
	SeasonEpisodes(context.Context, string, int, int) ([]catalog.SeasonEpisode, error)
}

type ReviewListRow struct {
	Review        Review
	Author        User
	Media         library.Media
	UpvoteCount   int64
	DownvoteCount int64
	ViewerVote    *string
}

type Service struct {
	store   Store
	catalog Catalog
}

func NewService(store Store, catalog Catalog) *Service {
	return &Service{store: store, catalog: catalog}
}

func (s *Service) ListReviews(ctx context.Context, viewerID *string, mediaType string, tmdbID int64, variant string, targetType string, seasonNumber *int, episodeNumber *int, sortField string, page int, size int) (PagedResponse[ReviewResponse], error) {
	mediaType, variant, err := library.NormalizeMedia(mediaType, variant)
	if err != nil {
		return PagedResponse[ReviewResponse]{}, err
	}
	seasonNumber = normalizeSeasonForVariant(variant, seasonNumber)
	target, err := parseTarget(mediaType, targetType, seasonNumber, episodeNumber)
	if err != nil {
		return PagedResponse[ReviewResponse]{}, err
	}
	media, ok, err := s.store.FindMedia(ctx, mediaType, tmdbID, variant)
	if err != nil {
		return PagedResponse[ReviewResponse]{}, err
	}
	page, size = paging.Clamp(page, size, 20, 100)
	if !ok {
		return buildReviewPage(nil, viewerID, 0, page, size), nil
	}
	rows, total, err := s.store.ListReviewPageByTarget(ctx, viewerID, media, target, sortField, size, page*size)
	if err != nil {
		return PagedResponse[ReviewResponse]{}, err
	}
	return buildReviewPage(rows, viewerID, total, page, size), nil
}

// ListOwnReview returns the viewer's review of the target as a page of zero or one reviews.
func (s *Service) ListOwnReview(ctx context.Context, userID string, mediaType string, tmdbID int64, variant string, targetType string, seasonNumber *int, episodeNumber *int) (PagedResponse[ReviewResponse], error) {
	none := paging.New([]ReviewResponse{}, 0, 1, 0)
	mediaType, variant, err := library.NormalizeMedia(mediaType, variant)
	if err != nil {
		return none, err
	}
	target, err := parseTarget(mediaType, targetType, normalizeSeasonForVariant(variant, seasonNumber), episodeNumber)
	if err != nil {
		return none, err
	}
	media, ok, err := s.store.FindMedia(ctx, mediaType, tmdbID, variant)
	if err != nil || !ok {
		return none, err
	}
	review, ok, err := s.store.FindExistingReview(ctx, userID, media.ID, target)
	if err != nil || !ok {
		return none, err
	}
	response, err := s.mapReview(ctx, &userID, review)
	if err != nil {
		return none, err
	}
	return paging.New([]ReviewResponse{response}, 0, 1, 1), nil
}

func (s *Service) ListUserReviews(ctx context.Context, viewerID *string, username string, page int, size int) (PagedResponse[ReviewResponse], error) {
	user, ok, err := s.store.FindReviewUserByUsername(ctx, strings.TrimSpace(username))
	if err != nil {
		return PagedResponse[ReviewResponse]{}, err
	}
	if !ok || !user.IsActive {
		return PagedResponse[ReviewResponse]{}, NewHTTPError(404, "User not found")
	}
	return s.ListUserReviewsForAuthor(ctx, viewerID, user, page, size)
}

func (s *Service) ListUserReviewsForAuthor(ctx context.Context, viewerID *string, user User, page int, size int) (PagedResponse[ReviewResponse], error) {
	page, size = paging.Clamp(page, size, 20, 100)
	rows, total, err := s.store.ListReviewPageByUser(ctx, viewerID, user, size, page*size)
	if err != nil {
		return PagedResponse[ReviewResponse]{}, err
	}
	return buildReviewPage(rows, viewerID, total, page, size), nil
}

func (s *Service) UpsertReview(ctx context.Context, userID string, mediaType string, tmdbID int64, variant string, targetType string, seasonNumber *int, episodeNumber *int, request CreateReviewRequest) (ReviewResponse, error) {
	mediaType, variant, err := library.NormalizeMedia(mediaType, variant)
	if err != nil {
		return ReviewResponse{}, err
	}
	seasonNumber = normalizeSeasonForVariant(variant, seasonNumber)
	target, err := parseTarget(mediaType, targetType, seasonNumber, episodeNumber)
	if err != nil {
		return ReviewResponse{}, err
	}
	if err := s.validateTargetExists(ctx, mediaType, int(tmdbID), variant, target); err != nil {
		return ReviewResponse{}, err
	}
	body, err := normalizeBody(request.Body)
	if err != nil {
		return ReviewResponse{}, err
	}
	sentiment, err := normalizeSentiment(request.Sentiment)
	if err != nil {
		return ReviewResponse{}, err
	}
	media, err := library.ResolveOrCreateMedia(ctx, s.store, s.catalog, mediaType, tmdbID, variant)
	if err != nil {
		return ReviewResponse{}, err
	}
	review, ok, err := s.store.FindExistingReview(ctx, userID, media.ID, target)
	if err != nil {
		return ReviewResponse{}, err
	}
	created := !ok
	if !ok {
		review = Review{
			UserID:        userID,
			MediaID:       media.ID,
			TargetType:    target.TargetType,
			SeasonNumber:  target.SeasonNumber,
			EpisodeNumber: target.EpisodeNumber,
			Visibility:    "public",
		}
	}
	review.Body = body
	review.Sentiment = sentiment
	saved, err := s.store.SaveReview(ctx, review)
	if err != nil {
		return ReviewResponse{}, err
	}
	if created {
		if err := s.store.CreateReviewActivity(ctx, reviewActivity(userID, media.ID, saved.ID, target)); err != nil {
			return ReviewResponse{}, err
		}
	}
	return s.mapReview(ctx, &userID, saved)
}

func (s *Service) GetReview(ctx context.Context, viewerID *string, reviewID string) (ReviewResponse, error) {
	review, ok, err := s.store.FindReviewByID(ctx, reviewID)
	if err != nil {
		return ReviewResponse{}, err
	}
	if !ok {
		return ReviewResponse{}, NewHTTPError(404, "Review not found")
	}
	return s.mapReview(ctx, viewerID, review)
}

func (s *Service) VoteReview(ctx context.Context, userID string, reviewID string, rawVote string) (ReviewResponse, error) {
	vote, err := normalizeVote(rawVote)
	if err != nil {
		return ReviewResponse{}, err
	}
	review, ok, err := s.store.FindReviewByID(ctx, reviewID)
	if err != nil {
		return ReviewResponse{}, err
	}
	if !ok {
		return ReviewResponse{}, NewHTTPError(404, "Review not found")
	}
	if review.UserID == userID {
		return ReviewResponse{}, NewHTTPError(400, "You cannot vote on your own review")
	}
	if err := s.store.SetReviewVote(ctx, userID, reviewID, vote); err != nil {
		return ReviewResponse{}, err
	}
	return s.mapReview(ctx, &userID, review)
}

func (s *Service) ClearVote(ctx context.Context, userID string, reviewID string) error {
	if _, ok, err := s.store.FindReviewByID(ctx, reviewID); err != nil {
		return err
	} else if !ok {
		return NewHTTPError(404, "Review not found")
	}
	return s.store.ClearReviewVote(ctx, userID, reviewID)
}

func reviewActivity(userID string, mediaID string, reviewID string, target ReviewTarget) ReviewActivity {
	activity := ReviewActivity{
		ActorID:      userID,
		ActivityType: "review_published",
		MediaID:      mediaID,
		ReviewID:     reviewID,
		Metadata:     `{"scope":"media"}`,
	}
	switch target.TargetType {
	case "season":
		activity.Metadata = `{"scope":"season","seasonNumber":` + strconv.Itoa(*target.SeasonNumber) + `}`
	case "episode":
		activity.SeasonNumber = target.SeasonNumber
		activity.EpisodeNumber = target.EpisodeNumber
		activity.Metadata = `{"scope":"episode","seasonNumber":` + strconv.Itoa(*target.SeasonNumber) + `,"episodeNumber":` + strconv.Itoa(*target.EpisodeNumber) + `}`
	}
	return activity
}

func (s *Service) mapReview(ctx context.Context, viewerID *string, review Review) (ReviewResponse, error) {
	author, ok, err := s.store.FindReviewUserByID(ctx, review.UserID)
	if err != nil {
		return ReviewResponse{}, err
	}
	if !ok || !author.IsActive {
		return ReviewResponse{}, NewHTTPError(404, "Review not found")
	}
	media, ok, err := s.store.FindMediaByID(ctx, review.MediaID)
	if err != nil {
		return ReviewResponse{}, err
	}
	if !ok {
		return ReviewResponse{}, NewHTTPError(404, "Review not found")
	}
	upvotes, downvotes, err := s.store.ReviewVoteCounts(ctx, review.ID)
	if err != nil {
		return ReviewResponse{}, err
	}
	var viewerVote *string
	if viewerID != nil {
		viewerVote, err = s.store.ViewerVote(ctx, *viewerID, review.ID)
		if err != nil {
			return ReviewResponse{}, err
		}
	}
	return toReviewResponse(review, author, media, upvotes, downvotes, viewerVote, viewerID), nil
}

func toReviewResponse(review Review, author User, media library.Media, upvotes int64, downvotes int64, viewerVote *string, viewerID *string) ReviewResponse {
	return ReviewResponse{
		ID: review.ID,
		Author: ActorSummary{
			ID:        author.ID,
			Username:  author.Username,
			AvatarURL: author.AvatarURL,
			Role:      author.Role,
			IsCritic:  author.IsCritic,
		},
		Media: MediaSummary{
			MediaType:    media.MediaType,
			TMDBID:       media.TMDBID,
			Title:        media.Title,
			PosterPath:   media.PosterPath,
			MediaVariant: media.Variant,
			ParentTitle:  catalog.SpecialsParentTitle(media.Variant, media.Title),
		},
		TargetType:    review.TargetType,
		SeasonNumber:  review.SeasonNumber,
		EpisodeNumber: review.EpisodeNumber,
		Sentiment:     review.Sentiment,
		Body:          review.Body,
		CreatedAt:     timefmt.RFC3339(review.CreatedAt),
		UpdatedAt:     timefmt.RFC3339(review.UpdatedAt),
		UpvoteCount:   upvotes,
		DownvoteCount: downvotes,
		RankingScore:  wilsonLowerBound(upvotes, downvotes),
		ViewerVote:    viewerVote,
		OwnedByViewer: viewerID != nil && *viewerID == author.ID,
		Visibility:    review.Visibility,
	}
}

func buildReviewPage(rows []ReviewListRow, viewerID *string, total int64, page int, size int) PagedResponse[ReviewResponse] {
	content := make([]ReviewResponse, 0, len(rows))
	for _, row := range rows {
		content = append(content, toReviewResponse(row.Review, row.Author, row.Media, row.UpvoteCount, row.DownvoteCount, row.ViewerVote, viewerID))
	}
	return paging.New(content, page, size, total)
}

func (s *Service) validateTargetExists(ctx context.Context, mediaType string, tmdbID int, variant string, target ReviewTarget) error {
	if target.TargetType == "media" {
		if variant == "specials" {
			_, err := s.catalog.SpecialsDetail(ctx, tmdbID)
			return err
		}
		return nil
	}
	if target.TargetType == "season" {
		if variant == "specials" {
			_, err := s.catalog.SpecialsDetail(ctx, tmdbID)
			return err
		}
		detail, err := s.catalog.MediaMetadata(ctx, mediaType, tmdbID)
		if err != nil {
			return err
		}
		for _, season := range detail.Seasons {
			if season.SeasonNumber == *target.SeasonNumber {
				return nil
			}
		}
		return NewHTTPError(404, "Season not found")
	}
	episodes, err := s.catalog.SeasonEpisodes(ctx, mediaType, tmdbID, *target.SeasonNumber)
	if err != nil {
		return err
	}
	for _, episode := range episodes {
		if episode.EpisodeNumber == *target.EpisodeNumber {
			return nil
		}
	}
	return NewHTTPError(404, "Episode not found")
}

func parseTarget(mediaType string, rawTarget string, seasonNumber *int, episodeNumber *int) (ReviewTarget, error) {
	targetType := strings.ToLower(strings.TrimSpace(rawTarget))
	if targetType == "" {
		targetType = "media"
	}
	if targetType != "media" && targetType != "season" && targetType != "episode" {
		return ReviewTarget{}, NewHTTPError(400, "Unsupported review target")
	}
	if targetType != "media" && mediaType != "tv" {
		return ReviewTarget{}, NewHTTPError(400, "Season and episode reviews are TV-only")
	}
	if targetType == "media" {
		if seasonNumber != nil || episodeNumber != nil {
			return ReviewTarget{}, NewHTTPError(400, "Media reviews cannot include season or episode")
		}
		return ReviewTarget{TargetType: "media"}, nil
	}
	if targetType == "season" {
		if seasonNumber == nil || *seasonNumber < 0 || episodeNumber != nil {
			return ReviewTarget{}, NewHTTPError(400, "Season reviews require a non-negative season only")
		}
		return ReviewTarget{TargetType: "season", SeasonNumber: seasonNumber}, nil
	}
	if seasonNumber == nil || *seasonNumber < 0 || episodeNumber == nil || *episodeNumber <= 0 {
		return ReviewTarget{}, NewHTTPError(400, "Episode reviews require a non-negative season and positive episode")
	}
	return ReviewTarget{TargetType: "episode", SeasonNumber: seasonNumber, EpisodeNumber: episodeNumber}, nil
}

func normalizeSeasonForVariant(variant string, seasonNumber *int) *int {
	if variant == "specials" && seasonNumber != nil {
		return new(0)
	}
	return seasonNumber
}

func normalizeBody(rawBody string) (string, error) {
	body := strings.TrimSpace(rawBody)
	if body == "" {
		return "", NewHTTPError(400, "body must not be blank")
	}
	if utf8.RuneCountInString(body) > maxReviewLength {
		return "", NewHTTPError(400, "body must be 5000 characters or fewer")
	}
	return body, nil
}

func normalizeSentiment(value *string) (*string, error) {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil, nil
	}
	sentiment := strings.ToLower(strings.TrimSpace(*value))
	if sentiment != "bad" && sentiment != "meh" && sentiment != "good" {
		return nil, NewHTTPError(400, "Unsupported review sentiment")
	}
	return &sentiment, nil
}

func normalizeVote(rawVote string) (string, error) {
	vote := strings.ToLower(strings.TrimSpace(rawVote))
	if vote != "upvote" && vote != "downvote" {
		if vote == "" {
			return "", NewHTTPError(400, "vote is required")
		}
		return "", NewHTTPError(400, "Unsupported review vote")
	}
	return vote, nil
}

func wilsonLowerBound(upvotes int64, downvotes int64) float64 {
	total := upvotes + downvotes
	if total == 0 {
		return 0
	}
	z := 1.96
	phat := float64(upvotes) / float64(total)
	numerator := phat + z*z/(2*float64(total)) - z*math.Sqrt((phat*(1-phat)+z*z/(4*float64(total)))/float64(total))
	denominator := 1 + z*z/float64(total)
	return numerator / denominator
}

func targetMatches(review Review, target ReviewTarget) bool {
	return review.TargetType == target.TargetType &&
		intPointersEqual(review.SeasonNumber, target.SeasonNumber) &&
		intPointersEqual(review.EpisodeNumber, target.EpisodeNumber)
}

func intPointersEqual(left *int, right *int) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

func mediaKey(mediaType string, tmdbID int64, variant string) string {
	return mediaType + ":" + strconv.FormatInt(tmdbID, 10) + ":" + variant
}

func newID() string {
	return uuid.NewV4().String()
}
