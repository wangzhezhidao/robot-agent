package apis

import (
	"net/http"
	"strings"

	"github.com/vlumi/tourian/config"
	"github.com/wangzhezhidao/robot-agent/internal/domain/tourian/episode"
	"github.com/wangzhezhidao/robot-agent/internal/domain/tourian/hub"
)

// newHandler mounts the platform's endpoints under /api and, when the console is served behind it, hands every other path to the console, so a phone needs one address and one certificate.
func newHandler(h *hub.Hub, episodes string, configs *config.Store) http.Handler {
	api := http.NewServeMux()
	api.HandleFunc("GET /robot", h.ServeRobot)
	api.HandleFunc("GET /camera", h.ServeCamera)
	api.HandleFunc("GET /console", h.ServeConsole)
	browse := episode.Handler(episodes)
	api.Handle("GET /episodes", browse)
	api.Handle("/config/", config.Handler(configs, h))
	mux := http.NewServeMux()
	mux.Handle("/api/", http.StripPrefix("/api", api))

	return allowOrigins(h, mux)
}

func tourianMiddleware(handler http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/v1/") {
				next.ServeHTTP(w, r)
				return
			}
			if strings.HasPrefix(r.URL.Path, "/api/") {
				handler.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// The console is served from another port than the platform, so its fetches are cross-origin; the hub's rule for browsers says which origins are let in.
func allowOrigins(h *hub.Hub, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" && h.AllowsOrigin(r, origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, PUT, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.Header().Add("Vary", "Origin")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
