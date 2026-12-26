package httpapi

import "net/http"

type RegisterRequest struct {
	Email         string `json:"email"`
	Username      string `json:"username"`
	Password      string `json:"password"`
	AgeConfirmed  bool   `json:"ageConfirmed"`
	AcceptedTerms bool   `json:"acceptedTerms"`
}

type LoginRequest struct {
	Identifier string `json:"identifier"`
	Password   string `json:"password"`
}

type UpdateProfileRequest struct {
	Bio *string `json:"bio"`
}

type DeleteAccountRequest struct {
	Password string `json:"password"`
}

type ForgotPasswordRequest struct {
	Email string `json:"email"`
}

type ResetPasswordRequest struct {
	Token           string `json:"token"`
	NewPassword     string `json:"newPassword"`
	ConfirmPassword string `json:"confirmPassword"`
}

type RequestInfo struct {
	IPAddress string
	UserAgent string
}

type AuthUser struct {
	ID            string  `json:"id"`
	Email         string  `json:"email"`
	Username      string  `json:"username"`
	Role          string  `json:"role"`
	IsCritic      bool    `json:"isCritic"`
	Bio           string  `json:"bio"`
	AvatarURL     *string `json:"avatarUrl"`
	BannerURL     *string `json:"bannerUrl"`
	EmailVerified bool    `json:"emailVerified"`
}

type UserSummaryResponse struct {
	ID        string  `json:"id"`
	Username  string  `json:"username"`
	AvatarURL *string `json:"avatarUrl"`
	Role      string  `json:"role"`
}

type ProfileStatsResponse struct {
	TotalShows      int64    `json:"totalShows"`
	TotalMovies     int64    `json:"totalMovies"`
	EpisodesWatched int64    `json:"episodesWatched"`
	MeanScore       *float64 `json:"meanScore"`
	DaysWatched     float64  `json:"daysWatched"`
	WatchingCount   int64    `json:"watchingCount"`
	CompletedCount  int64    `json:"completedCount"`
	PlanningCount   int64    `json:"planningCount"`
	PausedCount     int64    `json:"pausedCount"`
	DroppedCount    int64    `json:"droppedCount"`
	ReviewsWritten  int64    `json:"reviewsWritten"`
}

type UserProfileResponse struct {
	ID             string               `json:"id"`
	Username       string               `json:"username"`
	Role           string               `json:"role"`
	IsCritic       bool                 `json:"isCritic"`
	Bio            string               `json:"bio"`
	AvatarURL      *string              `json:"avatarUrl"`
	BannerURL      *string              `json:"bannerUrl"`
	EmailVerified  bool                 `json:"emailVerified"`
	CreatedAt      string               `json:"createdAt"`
	FollowersCount int64                `json:"followersCount"`
	FollowingCount int64                `json:"followingCount"`
	IsFollowing    bool                 `json:"isFollowing"`
	IsSelf         bool                 `json:"isSelf"`
	Stats          ProfileStatsResponse `json:"stats"`
	Visibility     string               `json:"visibility"`
}

type SessionAuthResult struct {
	User         AuthUser
	SessionToken string
}

type HTTPError struct {
	Status  int
	Message string
}

func NewHTTPError(status int, message string) HTTPError {
	return HTTPError{Status: status, Message: message}
}

func (e HTTPError) Error() string {
	return e.Message
}

func (e HTTPError) HTTPStatus() int {
	return e.Status
}

func (e HTTPError) HTTPMessage() string {
	return e.Message
}

func (s *Server) requestInfo(r *http.Request) RequestInfo {
	return RequestInfo{
		IPAddress: s.clientIP(r),
		UserAgent: r.UserAgent(),
	}
}
