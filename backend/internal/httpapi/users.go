package httpapi

import "net/http"

func (s *Server) handleUserSearch(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireApp().SearchUsers(r.Context(), r.URL.Query().Get("q"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleUserProfile(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireApp().GetProfile(r.Context(), r.PathValue("username"), s.viewerIDOrNil(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleUserFollowing(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireApp().ListFollowing(r.Context(), r.PathValue("username"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleUserFollowers(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireApp().ListFollowers(r.Context(), r.PathValue("username"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleUserFollow(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireApp().Follow(r.Context(), r.PathValue("username"), user.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleUserUnfollow(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireApp().Unfollow(r.Context(), r.PathValue("username"), user.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}
