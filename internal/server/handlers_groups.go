package server

import (
	"net/http"
	"strings"

	"eucli-link/internal/protocol"
)

func registerGroupRoutes(mux *http.ServeMux, st *Store) {
	mux.HandleFunc("POST /api/v1/groups", requireAccount(st, false, func(w http.ResponseWriter, r *http.Request) {
		var req protocol.CreateGroupRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		grp, err := st.CreateGroup(accountFromCtx(r.Context()), req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, grp)
	}))

	mux.HandleFunc("GET /api/v1/groups", requireAccount(st, false, func(w http.ResponseWriter, r *http.Request) {
		scope := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("scope")))
		writeJSON(w, http.StatusOK, st.ListGroups(accountFromCtx(r.Context()), scope, false))
	}))

	mux.HandleFunc("POST /api/v1/groups/{id}/join", requireAccount(st, false, func(w http.ResponseWriter, r *http.Request) {
		grp, err := st.JoinGroup(accountFromCtx(r.Context()), r.PathValue("id"))
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, grp)
	}))

	mux.HandleFunc("POST /api/v1/groups/{id}/invite", requireAccount(st, false, func(w http.ResponseWriter, r *http.Request) {
		var req protocol.InviteGroupMemberRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		member, err := st.InviteGroupMember(accountFromCtx(r.Context()), r.PathValue("id"), req.Username)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, member)
	}))

	mux.HandleFunc("POST /api/v1/groups/{id}/leave", requireAccount(st, false, func(w http.ResponseWriter, r *http.Request) {
		if err := st.LeaveGroup(accountFromCtx(r.Context()), r.PathValue("id")); err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, protocol.OKResponse{OK: true})
	}))

	mux.HandleFunc("GET /api/v1/groups/{id}/members", requireAccount(st, false, func(w http.ResponseWriter, r *http.Request) {
		members, err := st.ListGroupMembers(accountFromCtx(r.Context()), r.PathValue("id"), false)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, members)
	}))

	mux.HandleFunc("POST /api/v1/groups/{id}/messages", requireAccount(st, false, func(w http.ResponseWriter, r *http.Request) {
		var req protocol.SendGroupMessageRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		msg, err := st.SendGroupMessage(accountFromCtx(r.Context()), r.PathValue("id"), req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, msg)
	}))

	mux.HandleFunc("GET /api/v1/groups/{id}/messages", requireAccount(st, false, func(w http.ResponseWriter, r *http.Request) {
		msgs, err := st.ListGroupMessages(
			accountFromCtx(r.Context()),
			r.PathValue("id"),
			parseInt64Query(r, "after"),
			parseIntQuery(r, "limit"),
			false,
		)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, msgs)
	}))
}
