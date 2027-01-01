package server

import (
	"net/http"
	"strings"

	"eucli-link/internal/protocol"
)

func registerAdminRoutes(mux *http.ServeMux, holder *ConfigHolder, st *Store, ver string) {
	mux.HandleFunc("GET /api/v1/admin/overview", requireAccount(st, true, func(w http.ResponseWriter, _ *http.Request) {
		snap := holder.Snapshot()
		writeJSON(w, http.StatusOK, st.Overview(snap.Listen, maskSecret(snap.AuthKey), ver))
	}))

	mux.HandleFunc("GET /api/v1/admin/settings", requireAccount(st, true, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, st.GetSettings())
	}))

	mux.HandleFunc("PATCH /api/v1/admin/settings", requireAccount(st, true, func(w http.ResponseWriter, r *http.Request) {
		var req protocol.UpdateSettingsRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		updated, err := st.UpdateSettings(req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	}))

	mux.HandleFunc("POST /api/v1/admin/access-key/rotate", requireAccount(st, true, func(w http.ResponseWriter, r *http.Request) {
		var req protocol.RotateKeyRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		newKey, err := holder.RotateAuthKey(req.DryRun)
		if err != nil {
			writeAppError(w, err)
			return
		}
		resp := protocol.RotateKeyResponse{
			DryRun:    req.DryRun,
			KeyMasked: maskSecret(newKey),
		}
		if !req.DryRun {
			resp.NewKey = newKey
		}
		writeJSON(w, http.StatusOK, resp)
	}))

	mux.HandleFunc("GET /api/v1/admin/accounts", requireAccount(st, true, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, st.ListAccounts(false))
	}))

	mux.HandleFunc("POST /api/v1/admin/accounts/admin", requireAccount(st, true, func(w http.ResponseWriter, r *http.Request) {
		var req protocol.CreateAdminAccountRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		acc, err := st.CreateAdminAccount(req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, acc)
	}))

	mux.HandleFunc("PATCH /api/v1/admin/accounts/{username}/status", requireAccount(st, true, func(w http.ResponseWriter, r *http.Request) {
		var req protocol.UpdateAccountStatusRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		acc, err := st.SetAccountStatus(r.PathValue("username"), req.Status)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, acc)
	}))

	mux.HandleFunc("DELETE /api/v1/admin/accounts/{username}", requireAccount(st, true, func(w http.ResponseWriter, r *http.Request) {
		if err := st.DeleteAccount(r.PathValue("username")); err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, protocol.OKResponse{OK: true})
	}))

	mux.HandleFunc("GET /api/v1/admin/groups", requireAccount(st, true, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, st.ListGroups(accountFromCtx(r.Context()), "all", true))
	}))

	mux.HandleFunc("GET /api/v1/admin/groups/{id}/messages", requireAccount(st, true, func(w http.ResponseWriter, r *http.Request) {
		msgs, err := st.ListGroupMessages(
			accountFromCtx(r.Context()),
			r.PathValue("id"),
			parseInt64Query(r, "after"),
			parseIntQuery(r, "limit"),
			true,
		)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, msgs)
	}))

	mux.HandleFunc("DELETE /api/v1/admin/groups/{id}", requireAccount(st, true, func(w http.ResponseWriter, r *http.Request) {
		if err := st.DeleteGroup(r.PathValue("id")); err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, protocol.OKResponse{OK: true})
	}))

	mux.HandleFunc("GET /api/v1/admin/dms", requireAccount(st, true, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, st.AdminListDMThreads())
	}))

	mux.HandleFunc("GET /api/v1/admin/dms/messages", requireAccount(st, true, func(w http.ResponseWriter, r *http.Request) {
		userA := strings.TrimSpace(r.URL.Query().Get("a"))
		userB := strings.TrimSpace(r.URL.Query().Get("b"))
		if userA == "" || userB == "" {
			writeJSONError(w, http.StatusBadRequest, "INVALID_ARGUMENT", "必须同时指定查询参数 a 与 b")
			return
		}
		msgs, err := st.AdminReadDirectMessages(userA, userB, parseIntQuery(r, "limit"))
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, msgs)
	}))

	mux.HandleFunc("DELETE /api/v1/admin/forum/boards/{id}", requireAccount(st, true, func(w http.ResponseWriter, r *http.Request) {
		if err := st.DeleteBoard(r.PathValue("id")); err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, protocol.OKResponse{OK: true})
	}))

	mux.HandleFunc("DELETE /api/v1/admin/forum/posts/{id}", requireAccount(st, true, func(w http.ResponseWriter, r *http.Request) {
		if err := st.DeletePost(r.PathValue("id")); err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, protocol.OKResponse{OK: true})
	}))

	mux.HandleFunc("DELETE /api/v1/admin/forum/comments/{id}", requireAccount(st, true, func(w http.ResponseWriter, r *http.Request) {
		if err := st.DeleteComment(r.PathValue("id")); err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, protocol.OKResponse{OK: true})
	}))
}
