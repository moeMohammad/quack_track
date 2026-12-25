package app

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"quacktrack/backend/internal/httpapi"
)

var errNotFound = errors.New("not found")

type MemoryStore struct {
	banDeadlines            map[string]time.Time
	suspensionEnds          map[string]time.Time
	mu                      sync.Mutex
	users                   map[string]User
	credentials             map[string]Credential
	sessions                map[string]Session
	follows                 map[string]time.Time
	passwordResetTokens     []PasswordResetToken
	emailVerificationTokens []EmailVerificationToken
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		users:          map[string]User{},
		credentials:    map[string]Credential{},
		sessions:       map[string]Session{},
		follows:        map[string]time.Time{},
		banDeadlines:   map[string]time.Time{},
		suspensionEnds: map[string]time.Time{},
	}
}

func (s *MemoryStore) CreateUser(_ context.Context, user User, passwordHash string) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.users {
		if strings.EqualFold(existing.Email, user.Email) {
			return User{}, errConflict("Email is already in use")
		}
		if strings.EqualFold(existing.Username, user.Username) {
			return User{}, errConflict("Username is already taken")
		}
	}
	if user.CreatedAt.IsZero() {
		user.CreatedAt = time.Now().UTC()
	}
	if user.Role == "" {
		user.Role = "user"
	}
	if user.ProfileVisibility == "" {
		user.ProfileVisibility = "public"
	}
	s.users[user.ID] = user
	s.credentials[user.ID] = Credential{UserID: user.ID, PasswordHash: passwordHash}
	return user, nil
}

func (s *MemoryStore) FindUserByIdentifier(_ context.Context, identifier string) (User, Credential, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, user := range s.users {
		matches := strings.EqualFold(user.Username, identifier)
		if strings.Contains(identifier, "@") {
			matches = strings.EqualFold(user.Email, identifier)
		}
		if matches {
			return user, s.credentials[user.ID], nil
		}
	}
	return User{}, Credential{}, ErrUserNotFound
}

func (s *MemoryStore) FindUserByEmail(_ context.Context, email string) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, user := range s.users {
		if strings.EqualFold(user.Email, email) {
			return user, nil
		}
	}
	return User{}, ErrUserNotFound
}

func (s *MemoryStore) FindUserByID(_ context.Context, userID string) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.users[userID]
	if !ok {
		return User{}, ErrUserNotFound
	}
	return user, nil
}

func (s *MemoryStore) FindUserByUsername(_ context.Context, username string) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, user := range s.users {
		if strings.EqualFold(user.Username, username) {
			return user, nil
		}
	}
	return User{}, ErrUserNotFound
}

func (s *MemoryStore) FindUserBySessionHash(_ context.Context, sessionHash string, now time.Time) (User, time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[sessionHash]
	if !ok || session.RevokedAt != nil || !session.ExpiresAt.After(now) {
		return User{}, time.Time{}, ErrSessionNotFound
	}
	user, ok := s.users[session.UserID]
	if !ok {
		return User{}, time.Time{}, ErrSessionNotFound
	}
	return user, session.LastSeenAt, nil
}

func (s *MemoryStore) FindCredentialByUserID(_ context.Context, userID string) (Credential, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	credential, ok := s.credentials[userID]
	if !ok {
		return Credential{}, ErrCredentialNotFound
	}
	return credential, nil
}

func (s *MemoryStore) UpsertCredential(_ context.Context, credential Credential) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.credentials[credential.UserID] = credential
	return nil
}

func (s *MemoryStore) UpdateUserProfile(_ context.Context, userID string, bio *string) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.users[userID]
	if !ok {
		return User{}, errNotFound
	}
	if bio != nil {
		user.Bio = *bio
	}
	s.users[userID] = user
	return user, nil
}

func (s *MemoryStore) MarkUserEmailVerified(_ context.Context, userID string, verifiedAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.users[userID]
	if !ok {
		return errNotFound
	}
	user.EmailVerifiedAt = &verifiedAt
	s.users[userID] = user
	return nil
}

func (s *MemoryStore) ExportUserData(_ context.Context, userID string) (map[string]json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	profile, err := json.Marshal(map[string]string{"username": s.users[userID].Username})
	if err != nil {
		return nil, err
	}
	return map[string]json.RawMessage{"profile": profile}, nil
}

func (s *MemoryStore) FindUsersPastBanDeadline(_ context.Context, now time.Time, limit int) ([]User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	users := []User{}
	for userID, deadline := range s.banDeadlines {
		user, ok := s.users[userID]
		if ok && user.AccountStatus == "banned" && !deadline.After(now) && len(users) < limit {
			users = append(users, user)
		}
	}
	return users, nil
}

func (s *MemoryStore) DeleteBannedUser(ctx context.Context, userID string, now time.Time) (bool, error) {
	s.mu.Lock()
	user, ok := s.users[userID]
	deadline, banned := s.banDeadlines[userID]
	s.mu.Unlock()
	if !ok || !banned || user.AccountStatus != "banned" || deadline.After(now) {
		return false, nil
	}
	return true, s.DeleteUser(ctx, userID)
}

func (s *MemoryStore) LiftExpiredSuspensions(_ context.Context, now time.Time) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var lifted int64
	for userID, end := range s.suspensionEnds {
		user, ok := s.users[userID]
		if ok && user.AccountStatus == "suspended" && !end.After(now) {
			user.AccountStatus = "active"
			s.users[userID] = user
			lifted++
		}
	}
	return lifted, nil
}

func (s *MemoryStore) DeleteUser(_ context.Context, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.users, userID)
	delete(s.banDeadlines, userID)
	delete(s.credentials, userID)
	for hash, session := range s.sessions {
		if session.UserID == userID {
			delete(s.sessions, hash)
		}
	}
	return nil
}

func (s *MemoryStore) CreateSession(_ context.Context, session Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[session.TokenHash] = session
	return nil
}

func (s *MemoryStore) TouchSession(_ context.Context, sessionHash string, now time.Time, expiresAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[sessionHash]
	if !ok || session.RevokedAt != nil || !session.ExpiresAt.After(now) {
		return nil
	}
	if now.Sub(session.LastSeenAt) < time.Hour {
		return nil
	}
	session.LastSeenAt = now
	session.ExpiresAt = expiresAt
	s.sessions[sessionHash] = session
	return nil
}

func (s *MemoryStore) RevokeSession(_ context.Context, sessionHash string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[sessionHash]
	if !ok {
		return nil
	}
	session.RevokedAt = &now
	s.sessions[sessionHash] = session
	return nil
}

func (s *MemoryStore) RevokeSessionsForUser(_ context.Context, userID string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for hash, session := range s.sessions {
		if session.UserID == userID && session.RevokedAt == nil {
			session.RevokedAt = &now
			s.sessions[hash] = session
		}
	}
	return nil
}

func (s *MemoryStore) SavePasswordResetToken(_ context.Context, token PasswordResetToken) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.passwordResetTokens = append(s.passwordResetTokens, token)
	return nil
}

func (s *MemoryStore) FindPasswordResetToken(_ context.Context, tokenHash string) (PasswordResetToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, token := range s.passwordResetTokens {
		if token.TokenHash == tokenHash {
			return token, nil
		}
	}
	return PasswordResetToken{}, ErrPasswordResetTokenNotFound
}

func (s *MemoryStore) MarkPasswordResetTokenUsed(_ context.Context, tokenHash string, usedAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.passwordResetTokens {
		if s.passwordResetTokens[index].TokenHash == tokenHash {
			s.passwordResetTokens[index].UsedAt = &usedAt
		}
	}
	return nil
}

func (s *MemoryStore) MarkUnusedPasswordResetTokensUsedForUser(_ context.Context, userID string, usedAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.passwordResetTokens {
		if s.passwordResetTokens[index].UserID == userID && s.passwordResetTokens[index].UsedAt == nil {
			s.passwordResetTokens[index].UsedAt = &usedAt
		}
	}
	return nil
}

func (s *MemoryStore) SaveEmailVerificationToken(_ context.Context, token EmailVerificationToken) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.emailVerificationTokens = append(s.emailVerificationTokens, token)
	return nil
}

func (s *MemoryStore) FindEmailVerificationToken(_ context.Context, tokenHash string) (EmailVerificationToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, token := range s.emailVerificationTokens {
		if token.TokenHash == tokenHash {
			return token, nil
		}
	}
	return EmailVerificationToken{}, ErrEmailVerificationTokenNotFound
}

func (s *MemoryStore) MarkEmailVerificationTokenUsed(_ context.Context, tokenHash string, usedAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.emailVerificationTokens {
		if s.emailVerificationTokens[index].TokenHash == tokenHash {
			s.emailVerificationTokens[index].UsedAt = &usedAt
		}
	}
	return nil
}

func (s *MemoryStore) MarkUnusedEmailVerificationTokensUsedForUser(_ context.Context, userID string, usedAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.emailVerificationTokens {
		if s.emailVerificationTokens[index].UserID == userID && s.emailVerificationTokens[index].UsedAt == nil {
			s.emailVerificationTokens[index].UsedAt = &usedAt
		}
	}
	return nil
}

func (s *MemoryStore) SearchActiveUsers(_ context.Context, query string, limit int) ([]User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	query = strings.ToLower(strings.TrimSpace(query))
	users := make([]User, 0)
	for _, user := range s.users {
		if user.IsActive && strings.Contains(strings.ToLower(user.Username), query) {
			users = append(users, user)
		}
	}
	sort.SliceStable(users, func(i, j int) bool {
		return strings.ToLower(users[i].Username) < strings.ToLower(users[j].Username)
	})
	return limitUsers(users, limit), nil
}

func (s *MemoryStore) ListFollowingUsers(_ context.Context, userID string, limit int) ([]User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	users := make([]User, 0)
	for key := range s.follows {
		followerID, followeeID := splitFollowKey(key)
		if followerID != userID {
			continue
		}
		user, ok := s.users[followeeID]
		if ok && user.IsActive {
			users = append(users, user)
		}
	}
	s.sortByFollowCreatedAtDesc(users, func(user User) string {
		return followKey(userID, user.ID)
	})
	return limitUsers(users, limit), nil
}

func (s *MemoryStore) ListFollowerUsers(_ context.Context, userID string, limit int) ([]User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	users := make([]User, 0)
	for key := range s.follows {
		followerID, followeeID := splitFollowKey(key)
		if followeeID != userID {
			continue
		}
		user, ok := s.users[followerID]
		if ok && user.IsActive {
			users = append(users, user)
		}
	}
	s.sortByFollowCreatedAtDesc(users, func(user User) string {
		return followKey(user.ID, userID)
	})
	return limitUsers(users, limit), nil
}

func (s *MemoryStore) CountFollowers(_ context.Context, userID string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var count int64
	for key := range s.follows {
		followerID, followeeID := splitFollowKey(key)
		user, ok := s.users[followerID]
		if followeeID == userID && ok && user.IsActive {
			count++
		}
	}
	return count, nil
}

func (s *MemoryStore) CountFollowing(_ context.Context, userID string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var count int64
	for key := range s.follows {
		followerID, followeeID := splitFollowKey(key)
		user, ok := s.users[followeeID]
		if followerID == userID && ok && user.IsActive {
			count++
		}
	}
	return count, nil
}

func (s *MemoryStore) IsFollowing(_ context.Context, followerID string, followeeID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.follows[followKey(followerID, followeeID)]
	return ok, nil
}

func (s *MemoryStore) SaveFollow(_ context.Context, followerID string, followeeID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := followKey(followerID, followeeID)
	if _, ok := s.follows[key]; !ok {
		s.follows[key] = time.Now().UTC()
	}
	return nil
}

func (s *MemoryStore) DeleteFollow(_ context.Context, followerID string, followeeID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.follows, followKey(followerID, followeeID))
	return nil
}

func (s *MemoryStore) ProfileStats(_ context.Context, _ string) (httpapi.ProfileStatsResponse, error) {
	return httpapi.ProfileStatsResponse{}, nil
}

func (s *MemoryStore) sortByFollowCreatedAtDesc(users []User, key func(User) string) {
	sort.SliceStable(users, func(i, j int) bool {
		left := s.follows[key(users[i])]
		right := s.follows[key(users[j])]
		if !left.Equal(right) {
			return left.After(right)
		}
		return strings.ToLower(users[i].Username) < strings.ToLower(users[j].Username)
	})
}

func limitUsers(users []User, limit int) []User {
	if limit <= 0 || len(users) <= limit {
		return users
	}
	return users[:limit]
}

func followKey(followerID string, followeeID string) string {
	return followerID + ":" + followeeID
}

func splitFollowKey(key string) (string, string) {
	followerID, followeeID, ok := strings.Cut(key, ":")
	if !ok {
		return "", ""
	}
	return followerID, followeeID
}

func errConflict(message string) error {
	return httpapi.NewHTTPError(409, message)
}
