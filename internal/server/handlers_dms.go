package server

import (
	"net/http"

	"eucli-link/internal/protocol"
)

func registerDMRoutes(mux *http.ServeMux, st *Store) {
	mux.HandleFunc("POST /api/v1/dms", requireAccount(st, false, func(w http.ResponseWriter, r *http.Request) {
		var req protocol.SendDMRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		msg, err := st.SendDirectMessage(accountFromCtx(r.Context()), req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, msg)
	}))

	mux.HandleFunc("GET /api/v1/dms", requireAccount(st, false, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, st.ListDMConversations(accountFromCtx(r.Context())))
	}))

	mux.HandleFunc("GET /api/v1/dms/{username}", requireAccount(st, false, func(w http.ResponseWriter, r *http.Request) {
		msgs, err := st.ReadDirectMessages(
			accountFromCtx(r.Context()),
			r.PathValue("username"),
			parseInt64Query(r, "after"),
			parseIntQuery(r, "limit"),
		)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, msgs)
	}))
}
