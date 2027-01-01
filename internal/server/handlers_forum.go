package server

import (
	"net/http"
	"strings"

	"eucli-link/internal/protocol"
)

func registerForumRoutes(mux *http.ServeMux, st *Store) {
	mux.HandleFunc("POST /api/v1/forum/boards", requireAccount(st, false, func(w http.ResponseWriter, r *http.Request) {
		var req protocol.CreateBoardRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		b, err := st.CreateBoard(accountFromCtx(r.Context()), req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, b)
	}))

	mux.HandleFunc("GET /api/v1/forum/boards", requireAccount(st, false, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, st.ListBoards())
	}))

	mux.HandleFunc("POST /api/v1/forum/posts", requireAccount(st, false, func(w http.ResponseWriter, r *http.Request) {
		var req protocol.CreatePostRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		p, err := st.CreatePost(accountFromCtx(r.Context()), req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, p)
	}))

	mux.HandleFunc("GET /api/v1/forum/posts", requireAccount(st, false, func(w http.ResponseWriter, r *http.Request) {
		boardID := strings.TrimSpace(r.URL.Query().Get("board"))
		writeJSON(w, http.StatusOK, st.ListPosts(boardID, parseIntQuery(r, "limit")))
	}))

	mux.HandleFunc("GET /api/v1/forum/posts/{id}", requireAccount(st, false, func(w http.ResponseWriter, r *http.Request) {
		detail, err := st.ReadPost(r.PathValue("id"))
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, detail)
	}))

	mux.HandleFunc("POST /api/v1/forum/posts/{id}/comments", requireAccount(st, false, func(w http.ResponseWriter, r *http.Request) {
		var req protocol.CreateCommentRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		cmt, err := st.CreateComment(accountFromCtx(r.Context()), r.PathValue("id"), req.Content)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, cmt)
	}))

	mux.HandleFunc("POST /api/v1/forum/comments/{id}/replies", requireAccount(st, false, func(w http.ResponseWriter, r *http.Request) {
		var req protocol.CreateCommentRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		rep, err := st.CreateReply(accountFromCtx(r.Context()), r.PathValue("id"), req.Content)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, rep)
	}))
}
