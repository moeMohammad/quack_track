package reviews

import (
	"context"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"quacktrack/backend/internal/catalog"
	"quacktrack/backend/internal/library"
)

const maxReviewLength = 5000

type Store interface {
	FindReviewUserByID(context.Context, string) (User, bool, error)
	FindReviewUserByUsername(context.Context, string) (User, bool, error)
	FindMedia(context.Context, string, int64, string) (library.Media, bool, error)
	SaveMedia(context.Context, library.Media) (library.Media, error)
	FindReviewByID(context.Context, string) (Review, bool, error)
	FindExistingReview(context.Context, string, string, ReviewTarget) (Review, bool, error)
	SaveReview(context.Context, Review) (Review, error)
	ListReviewsByTarget(context.Context, string, ReviewTarget) ([]Review, error)
	ListReviewsByUser(context.Context, string) ([]Review, error)
	SetReviewVote(context.Context, string, string, string) error
	ClearReviewVote(context.Context, string, string) error
	ReviewVoteCounts(context.Context, string) (int64, int64, error)
	ViewerVote(context.Context, string, string) (*string, error)
	CreateReviewActivity(context.Context, ReviewActivity) error
}

type Catalog interface {
	MediaDetail(context.Context, string, int) (catalog.MediaDetail, error)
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

type pagedReviewStore interface {
	ListReviewPageByTarget(ctx context.Context, viewerID *string, media library.Media, target ReviewTarget, sortField string, limit int, offset int) ([]ReviewListRow, int64, error)
	ListReviewPageByUser(ctx context.Context, viewerID *string, author User, limit int, offset int) ([]ReviewListRow, int64, error)
}

type metadataCatalog interface {
	MediaMetadata(context.Context, string, int) (catalog.MediaDetail, error)
}

type Service struct {
	store   Store
	catalog Catalog
}

func NewService(store Store, catalog Catalog) *Service {
	return &Service{store: store, catalog: catalog}
}

func (s *Service) ListReviews(ctx context.Context, viewerID *string, mediaType string, tmdbID int64, variant string, targetType string, seasonNumber *int, episodeNumber *int, sortField string, page int, size int) (PagedResponse[ReviewResponse], error) {
	mediaType, variant, err := normalizeMedia(mediaType, variant)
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
	if !ok {
		return pageReviews([]ReviewResponse{}, page, size), nil
	}
	page, size = normalizeReviewPage(page, size)
	if pagedStore, ok := s.store.(pagedReviewStore); ok {
		rows, total, err := pagedStore.ListReviewPageByTarget(ctx, viewerID, media, target, sortField, size, page*size)
		if err != nil {
			return PagedResponse[ReviewResponse]{}, err
		}
		return buildReviewPage(rows, viewerID, total, page, size), nil
	}
	reviews, err := s.store.ListReviewsByTarget(ctx, media.ID, target)
	if err != nil {
		return PagedResponse[ReviewResponse]{}, err
	}
	responses, err := s.mapReviews(ctx, viewerID, reviews, &media, nil)
	if err != nil {
		return PagedResponse[ReviewResponse]{}, err
	}
	sortReviewResponses(responses, sortField)
	return pageReviews(responses, page, size), nil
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
	page, size = normalizeReviewPage(page, size)
	if pagedStore, ok := s.store.(pagedReviewStore); ok {
		rows, total, err := pagedStore.ListReviewPageByUser(ctx, viewerID, user, size, page*size)
		if err != nil {
			return PagedResponse[ReviewResponse]{}, err
		}
		return buildReviewPage(rows, viewerID, total, page, size), nil
	}
	reviews, err := s.store.ListReviewsByUser(ctx, user.ID)
	if err != nil {
		return PagedResponse[ReviewResponse]{}, err
	}
	responses, err := s.mapReviews(ctx, viewerID, reviews, nil, &user)
	if err != nil {
		return PagedResponse[ReviewResponse]{}, err
	}
	sortReviewResponses(responses, "recent")
	return pageReviews(responses, page, size), nil
}

func (s *Service) UpsertReview(ctx context.Context, userID string, mediaType string, tmdbID int64, variant string, targetType string, seasonNumber *int, episodeNumber *int, request CreateReviewRequest) (ReviewResponse, error) {
	mediaType, variant, err := normalizeMedia(mediaType, variant)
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
	media, err := s.resolveOrCreateMedia(ctx, mediaType, tmdbID, variant)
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
		activity.Metadata = `{"scope":"season","seasonNumber":` + strconv.Itoa(intPointerValue(target.SeasonNumber)) + `}`
	case "episode":
		activity.SeasonNumber = target.SeasonNumber
		activity.EpisodeNumber = target.EpisodeNumber
		activity.Metadata = `{"scope":"episode","seasonNumber":` + strconv.Itoa(intPointerValue(target.SeasonNumber)) + `,"episodeNumber":` + strconv.Itoa(intPointerValue(target.EpisodeNumber)) + `}`
	}
	return activity
}

func (s *Service) mapReviews(ctx context.Context, viewerID *string, reviews []Review, sharedMedia *library.Media, sharedAuthor *User) ([]ReviewResponse, error) {
	responses := make([]ReviewResponse, 0, len(reviews))
	for _, review := range reviews {
		response, err := s.mapReviewWithHints(ctx, viewerID, review, sharedMedia, sharedAuthor)
		if err != nil {
			return nil, err
		}
		responses = append(responses, response)
	}
	return responses, nil
}

func (s *Service) mapReview(ctx context.Context, viewerID *string, review Review) (ReviewResponse, error) {
	return s.mapReviewWithHints(ctx, viewerID, review, nil, nil)
}

func (s *Service) mapReviewWithHints(ctx context.Context, viewerID *string, review Review, sharedMedia *library.Media, sharedAuthor *User) (ReviewResponse, error) {
	var author User
	if sharedAuthor != nil && sharedAuthor.ID == review.UserID {
		author = *sharedAuthor
	} else {
		var ok bool
		var err error
		author, ok, err = s.store.FindReviewUserByID(ctx, review.UserID)
		if err != nil {
			return ReviewResponse{}, err
		}
		if !ok || !author.IsActive {
			return ReviewResponse{}, NewHTTPError(404, "Review not found")
		}
	}
	var media library.Media
	if sharedMedia != nil && sharedMedia.ID == review.MediaID {
		media = *sharedMedia
	} else {
		var ok bool
		var err error
		media, ok, err = s.findMediaByID(ctx, review.MediaID)
		if err != nil {
			return ReviewResponse{}, err
		}
		if !ok {
			return ReviewResponse{}, NewHTTPError(404, "Review not found")
		}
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
	visibility := review.Visibility
	if visibility == "" {
		visibility = "public"
	}
	return ReviewResponse{
		ID: review.ID,
		Author: ActorSummary{
			ID:        author.ID,
			Username:  author.Username,
			AvatarURL: author.AvatarURL,
			Role:      author.Role,
		},
		Media: MediaSummary{
			MediaType:    media.MediaType,
			TMDBID:       media.TMDBID,
			Title:        media.Title,
			PosterPath:   media.PosterPath,
			MediaVariant: media.Variant,
			ParentTitle:  parentTitle(media),
		},
		TargetType:    review.TargetType,
		SeasonNumber:  review.SeasonNumber,
		EpisodeNumber: review.EpisodeNumber,
		Sentiment:     review.Sentiment,
		Body:          review.Body,
		CreatedAt:     formatTime(review.CreatedAt),
		UpdatedAt:     formatTime(review.UpdatedAt),
		UpvoteCount:   upvotes,
		DownvoteCount: downvotes,
		RankingScore:  wilsonLowerBound(upvotes, downvotes),
		ViewerVote:    viewerVote,
		OwnedByViewer: viewerID != nil && *viewerID == author.ID,
		Visibility:    visibility,
	}
}

func buildReviewPage(rows []ReviewListRow, viewerID *string, total int64, page int, size int) PagedResponse[ReviewResponse] {
	content := make([]ReviewResponse, 0, len(rows))
	for _, row := range rows {
		content = append(content, toReviewResponse(row.Review, row.Author, row.Media, row.UpvoteCount, row.DownvoteCount, row.ViewerVote, viewerID))
	}
	totalPages := 0
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(size)))
	}
	return PagedResponse[ReviewResponse]{
		Content:       content,
		Page:          page,
		Size:          size,
		TotalElements: total,
		TotalPages:    totalPages,
		Last:          totalPages == 0 || page+1 >= totalPages,
	}
}

func normalizeReviewPage(page int, size int) (int, int) {
	if page < 0 {
		page = 0
	}
	if size <= 0 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	return page, size
}

func (s *Service) resolveOrCreateMedia(ctx context.Context, mediaType string, tmdbID int64, variant string) (library.Media, error) {
	if media, ok, err := s.store.FindMedia(ctx, mediaType, tmdbID, variant); err != nil || ok {
		return media, err
	}
	var parent *library.Media
	var detail catalog.MediaDetail
	var err error
	if variant == "specials" {
		parentMedia, err := s.resolveOrCreateMedia(ctx, mediaType, tmdbID, "main")
		if err != nil {
			return library.Media{}, err
		}
		parent = &parentMedia
		detail, err = s.catalog.SpecialsDetail(ctx, int(tmdbID))
	} else {
		detail, err = s.mediaMetadata(ctx, mediaType, int(tmdbID))
	}
	if err != nil {
		return library.Media{}, err
	}
	media := library.Media{
		ID:           newID(),
		MediaType:    mediaType,
		TMDBID:       tmdbID,
		Variant:      variant,
		Title:        detail.Title,
		ReleaseDate:  parseDatePointer(detail.ReleaseDate),
		ReleaseYear:  detail.ReleaseYear,
		PosterPath:   detail.PosterPath,
		BackdropPath: detail.BackdropPath,
		Rating10:     detail.Rating10,
		Genres:       detail.Genres,
	}
	if media.Title == "" {
		media.Title = "Untitled"
	}
	if parent != nil {
		media.ParentMediaID = &parent.ID
		seasonNumber := 0
		media.VariantSeasonNumber = &seasonNumber
	}
	return s.store.SaveMedia(ctx, media)
}

func (s *Service) findMediaByID(ctx context.Context, mediaID string) (library.Media, bool, error) {
	for _, variant := range []string{"main", "specials"} {
		_ = variant
	}
	if finder, ok := s.store.(interface {
		FindMediaByID(context.Context, string) (library.Media, bool, error)
	}); ok {
		return finder.FindMediaByID(ctx, mediaID)
	}
	if memory, ok := s.store.(*MemoryStore); ok {
		memory.mu.Lock()
		defer memory.mu.Unlock()
		for _, media := range memory.media {
			if media.ID == mediaID {
				return media, true, nil
			}
		}
	}
	return library.Media{}, false, nil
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
			if target.SeasonNumber == nil || *target.SeasonNumber != 0 {
				return NewHTTPError(404, "Season not found")
			}
			_, err := s.catalog.SpecialsDetail(ctx, tmdbID)
			return err
		}
		detail, err := s.mediaMetadata(ctx, mediaType, tmdbID)
		if err != nil {
			return err
		}
		for _, season := range detail.Seasons {
			if target.SeasonNumber != nil && season.SeasonNumber == *target.SeasonNumber {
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

func (s *Service) mediaMetadata(ctx context.Context, mediaType string, tmdbID int) (catalog.MediaDetail, error) {
	if light, ok := s.catalog.(metadataCatalog); ok {
		return light.MediaMetadata(ctx, mediaType, tmdbID)
	}
	return s.catalog.MediaDetail(ctx, mediaType, tmdbID)
}

func normalizeMedia(mediaType string, variant string) (string, string, error) {
	mediaType = strings.ToLower(strings.TrimSpace(mediaType))
	if mediaType != "movie" && mediaType != "tv" {
		return "", "", NewHTTPError(400, "Unsupported media type")
	}
	variant = strings.ToLower(strings.TrimSpace(variant))
	if variant == "" {
		variant = "main"
	}
	if variant != "main" && variant != "specials" {
		return "", "", NewHTTPError(400, "Unsupported media variant")
	}
	return mediaType, variant, nil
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
		zero := 0
		return &zero
	}
	return seasonNumber
}

func normalizeBody(rawBody string) (string, error) {
	body := strings.TrimSpace(rawBody)
	if body == "" {
		return "", NewHTTPError(400, "body must not be blank")
	}
	if len(body) > maxReviewLength {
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

func sortReviewResponses(reviews []ReviewResponse, sortField string) {
	if strings.EqualFold(sortField, "recent") {
		sort.SliceStable(reviews, func(i, j int) bool {
			return reviews[i].UpdatedAt > reviews[j].UpdatedAt
		})
		return
	}
	sort.SliceStable(reviews, func(i, j int) bool {
		if reviews[i].RankingScore != reviews[j].RankingScore {
			return reviews[i].RankingScore > reviews[j].RankingScore
		}
		if reviews[i].UpvoteCount != reviews[j].UpvoteCount {
			return reviews[i].UpvoteCount > reviews[j].UpvoteCount
		}
		return reviews[i].UpdatedAt > reviews[j].UpdatedAt
	})
}

func pageReviews(reviews []ReviewResponse, page int, size int) PagedResponse[ReviewResponse] {
	if page < 0 {
		page = 0
	}
	if size <= 0 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	total := int64(len(reviews))
	totalPages := 0
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(size)))
	}
	from := min(page*size, len(reviews))
	to := min(from+size, len(reviews))
	content := make([]ReviewResponse, 0, to-from)
	content = append(content, reviews[from:to]...)
	return PagedResponse[ReviewResponse]{
		Content:       content,
		Page:          page,
		Size:          size,
		TotalElements: total,
		TotalPages:    totalPages,
		Last:          totalPages == 0 || page+1 >= totalPages,
	}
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

func parentTitle(media library.Media) *string {
	if media.Variant != "specials" || media.Title == "" {
		return nil
	}
	suffix := ": Specials"
	if strings.HasSuffix(media.Title, suffix) {
		parent := strings.TrimSuffix(media.Title, suffix)
		return &parent
	}
	return nil
}

func parseDatePointer(value *string) *time.Time {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil
	}
	parsed, err := time.Parse(time.DateOnly, *value)
	if err != nil {
		return nil
	}
	return &parsed
}

func formatTime(value time.Time) string {
	if value.IsZero() {
		return time.Now().UTC().Format(time.RFC3339)
	}
	return value.UTC().Format(time.RFC3339)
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

func intPointerValue(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

func mediaKey(mediaType string, tmdbID int64, variant string) string {
	return mediaType + ":" + strconv.FormatInt(tmdbID, 10) + ":" + variant
}

func reactionKey(userID string, reviewID string) string {
	return userID + ":" + reviewID
}

func reviewIDFromReactionKey(key string) string {
	_, reviewID, ok := strings.Cut(key, ":")
	if !ok {
		return ""
	}
	return reviewID
}

func equalFold(left string, right string) bool {
	return strings.EqualFold(strings.TrimSpace(left), strings.TrimSpace(right))
}

func newID() string {
	return strconv.FormatInt(time.Now().UnixNano(), 36) + "-" + strconv.FormatInt(time.Now().UnixNano()%100000, 36)
}
