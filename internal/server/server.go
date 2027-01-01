package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"eucli-link/internal/exitcode"
	"eucli-link/internal/identity"
	"eucli-link/internal/protocol"
)

const maxRequestBodyBytes = 1 * 1024 * 1024

// HandlerSet holds the physically isolated External API mux and Loopback Admin channel mux.
type HandlerSet struct {
	ExternalHandler http.Handler
	AdminHandler    http.Handler
}

// NewHandlerSet builds isolated External and Admin HTTP handlers.
// Fails fast if prerequisite auth key or listener config is invalid.
func NewHandlerSet(holder *ConfigHolder, st *Store) (*HandlerSet, error) {
	cfg := holder.Snapshot()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	ver := exitcode.AppVersion()

	extMux := http.NewServeMux()
	extMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSONError(w, http.StatusNotFound, "NOT_FOUND", "路由不存在")
	})
	extMux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			writeJSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "仅支持 GET")
			return
		}
		writeJSON(w, http.StatusOK, protocol.HealthResponse{
			Status:  "ok",
			Version: ver,
			Ready:   true,
		})
	})

	apiMux := http.NewServeMux()
	apiMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSONError(w, http.StatusNotFound, "NOT_FOUND", "API 路由不存在")
	})
	apiMux.HandleFunc("GET /api/v1/ping", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, protocol.PingResponse{
			OK:      true,
			Version: ver,
			Service: identity.ServerBinName,
		})
	})

	registerAuthRoutes(apiMux, st)
	registerGroupRoutes(apiMux, st)
	registerDMRoutes(apiMux, st)
	registerForumRoutes(apiMux, st)
	registerAdminRoutes(apiMux, holder, st, ver)

	extMux.Handle("/api/v1/", requireDynamicBearer(holder, apiMux))

	adminMux := http.NewServeMux()
	adminMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSONError(w, http.StatusNotFound, "NOT_FOUND", "管理通道路由不存在")
	})
	adminMux.HandleFunc("/admin/v1/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			writeJSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "仅支持 GET")
			return
		}
		snap := holder.Snapshot()
		writeJSON(w, http.StatusOK, protocol.AdminStatusResponse{
			Channel:        "admin",
			Service:        identity.ServerBinName,
			Version:        ver,
			ExternalListen: snap.Listen,
			AuthConfigured: true,
		})
	})

	return &HandlerSet{
		ExternalHandler: extMux,
		AdminHandler:    adminMux,
	}, nil
}

func newHTTPServer(baseCtx context.Context, handler http.Handler) *http.Server {
	return &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: identity.ServerReadHeaderTimeout,
		ReadTimeout:       identity.ServerReadTimeout,
		WriteTimeout:      identity.ServerWriteTimeout,
		IdleTimeout:       identity.ServerIdleTimeout,
		BaseContext:       func(net.Listener) context.Context { return baseCtx },
	}
}

func shutdownAll(servers ...*http.Server) {
	shutCtx, cancel := context.WithTimeout(context.Background(), identity.ServerShutdownTimeout)
	defer cancel()
	var wg sync.WaitGroup
	for _, s := range servers {
		if s == nil {
			continue
		}
		wg.Add(1)
		go func(srv *http.Server) {
			defer wg.Done()
			if err := srv.Shutdown(shutCtx); err != nil {
				_ = srv.Close()
			}
		}(s)
	}
	wg.Wait()
}

// Serve binds validated listeners, emits EUCLI_LINK_READY on stdout, and serves until ctx cancellation.
func Serve(ctx context.Context, holder *ConfigHolder, st *Store, stdout io.Writer) error {
	handlers, err := NewHandlerSet(holder, st)
	if err != nil {
		return err
	}
	cfg := holder.Snapshot()

	extLn, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return exitcode.ConfigErr("BIND_FAILED", fmt.Sprintf("监听外部地址 %s 失败：%v", cfg.Listen, err), err)
	}
	defer func() { _ = extLn.Close() }()

	var adminLn net.Listener
	if cfg.AdminListen != "" {
		adminLn, err = net.Listen("tcp", cfg.AdminListen)
		if err != nil {
			return exitcode.ConfigErr("BIND_FAILED", fmt.Sprintf("监听管理通道地址 %s 失败：%v", cfg.AdminListen, err), err)
		}
		defer func() { _ = adminLn.Close() }()
	}

	serveCtx, cancelServe := context.WithCancel(ctx)
	defer cancelServe()

	extSrv := newHTTPServer(serveCtx, handlers.ExternalHandler)
	var adminSrv *http.Server
	if adminLn != nil {
		adminSrv = newHTTPServer(serveCtx, handlers.AdminHandler)
	}

	errCh := make(chan error, 2)
	var serveWG sync.WaitGroup
	startListener := func(srv *http.Server, ln net.Listener) {
		serveWG.Add(1)
		go func() {
			defer serveWG.Done()
			if serr := srv.Serve(ln); serr != nil && !errors.Is(serr, http.ErrServerClosed) {
				errCh <- serr
			}
		}()
	}
	startListener(extSrv, extLn)
	if adminSrv != nil {
		startListener(adminSrv, adminLn)
	}

	readyLine := fmt.Sprintf("%s listen=http://%s", identity.ReadySignalPrefix, extLn.Addr().String())
	if adminLn != nil {
		readyLine += fmt.Sprintf(" admin=http://%s", adminLn.Addr().String())
	}
	_, _ = fmt.Fprintln(stdout, readyLine)

	var runErr error
	select {
	case <-ctx.Done():
	case serr := <-errCh:
		runErr = exitcode.InternalErr("HTTP 服务运行异常退出", serr)
	}
	cancelServe()
	shutdownAll(extSrv, adminSrv)
	serveWG.Wait()
	return runErr
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBodyBytes+1))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_BODY", "读取请求体失败")
		return false
	}
	if len(raw) > maxRequestBodyBytes {
		writeJSONError(w, http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE", "请求体超出上限")
		return false
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_JSON", "请求体 JSON 格式错误")
		return false
	}
	return true
}

func parseInt64Query(r *http.Request, key string) int64 {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return 0
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 0 {
		return 0
	}
	return v
}

func parseIntQuery(r *http.Request, key string) int {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return 0
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 0 {
		return 0
	}
	return v
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, protocol.ErrorEnvelope{Code: code, Message: msg})
}

func writeAppError(w http.ResponseWriter, err error) {
	appErr := exitcode.FromError(err)
	status := http.StatusInternalServerError
	switch appErr.ExitCode {
	case exitcode.InvalidArgument:
		status = http.StatusBadRequest
	case exitcode.NotFound:
		status = http.StatusNotFound
	case exitcode.Conflict:
		status = http.StatusConflict
	case exitcode.AuthFailed:
		if appErr.Code == "FORBIDDEN" {
			status = http.StatusForbidden
		} else {
			status = http.StatusUnauthorized
		}
	}
	writeJSONError(w, status, appErr.Code, appErr.Message)
}
