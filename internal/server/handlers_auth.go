package server

import (
	"net/http"
	"strings"

	"eucli-link/internal/protocol"
)

func registerAuthRoutes(mux *http.ServeMux, st *Store) {
	mux.HandleFunc("POST /api/v1/auth/register", func(w http.ResponseWriter, r *http.Request) {
		var req protocol.RegisterRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		resp, err := st.RegisterUserAccount(req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, resp)
	})

	mux.HandleFunc("POST /api/v1/auth/admin-login", func(w http.ResponseWriter, r *http.Request) {
		var req protocol.AdminLoginRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		resp, err := st.AdminLogin(req.Username, req.Password)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	})

	mux.HandleFunc("POST /api/v1/auth/logout", requireAccount(st, false, func(w http.ResponseWriter, r *http.Request) {
		if err := st.RevokeSession(sessionTokenFromCtx(r.Context())); err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, protocol.OKResponse{OK: true})
	}))

	mux.HandleFunc("GET /api/v1/accounts/me", requireAccount(st, false, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, accountFromCtx(r.Context()))
	}))

	mux.HandleFunc("PATCH /api/v1/accounts/me", requireAccount(st, false, func(w http.ResponseWriter, r *http.Request) {
		var req protocol.UpdateProfileRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		acc, err := st.UpdateProfile(accountFromCtx(r.Context()).ID, req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, acc)
	}))

	mux.HandleFunc("GET /api/v1/accounts", requireAccount(st, false, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, st.ListAccounts(true))
	}))

	mux.HandleFunc("GET /api/v1/inbox", requireAccount(st, false, func(w http.ResponseWriter, r *http.Request) {
		unreadOnly := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("unreadOnly")), "true")
		limit := parseIntQuery(r, "limit")
		writeJSON(w, http.StatusOK, st.ListInbox(accountFromCtx(r.Context()).ID, unreadOnly, limit))
	}))

	mux.HandleFunc("POST /api/v1/inbox/read", requireAccount(st, false, func(w http.ResponseWriter, r *http.Request) {
		var req protocol.MarkInboxReadRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		marked, err := st.MarkInboxRead(accountFromCtx(r.Context()).ID, req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, protocol.MarkInboxReadResponse{MarkedCount: marked})
	}))
}
