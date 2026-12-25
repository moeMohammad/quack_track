package httpapi

import "net/http"

func (s *Server) handleUserSearch(w http.ResponseWriter, r *http.Request) {
	response, err := s.config.App.SearchUsers(r.Context(), r.URL.Query().Get("q"))
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleUserProfile(w http.ResponseWriter, r *http.Request) {
	response, err := s.config.App.GetProfile(r.Context(), r.PathValue("username"), s.viewerIDOrNil(r))
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleUserFollowing(w http.ResponseWriter, r *http.Request) {
	response, err := s.config.App.ListFollowing(r.Context(), r.PathValue("username"))
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleUserFollowers(w http.ResponseWriter, r *http.Request) {
	response, err := s.config.App.ListFollowers(r.Context(), r.PathValue("username"))
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleUserFollow(w http.ResponseWriter, r *http.Request, user AuthUser) {
	response, err := s.config.App.Follow(r.Context(), r.PathValue("username"), user.ID)
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleUserUnfollow(w http.ResponseWriter, r *http.Request, user AuthUser) {
	response, err := s.config.App.Unfollow(r.Context(), r.PathValue("username"), user.ID)
	writeResult(w, http.StatusOK, response, err)
}
