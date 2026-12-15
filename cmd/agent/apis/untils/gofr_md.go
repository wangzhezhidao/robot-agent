package utils

import (
	"net/http"
	"strings"
)

type statusOverrideWriter struct {
	http.ResponseWriter
	from int
	to   int
}

func (w *statusOverrideWriter) WriteHeader(code int) {
	if code == w.from {
		code = w.to
	}
	w.ResponseWriter.WriteHeader(code)
}

func CodeMd(inner http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			inner.ServeHTTP(&statusOverrideWriter{ResponseWriter: w, from: http.StatusCreated, to: http.StatusOK}, r)
			return
		}
		inner.ServeHTTP(w, r)
	})
}

// CORSMd 为 API 提供跨域支持，并拦截预检请求。
func CORSMd(inner http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")

		allowHeaders := r.Header.Get("Access-Control-Request-Headers")
		if strings.TrimSpace(allowHeaders) == "" {
			allowHeaders = "Content-Type, Authorization, AK, AccessKey, accesskey, X-Requested-With"
		}
		w.Header().Set("Access-Control-Allow-Headers", allowHeaders)
		w.Header().Set("Access-Control-Expose-Headers", "Content-Type")
		w.Header().Set("Vary", "Origin, Access-Control-Request-Method, Access-Control-Request-Headers")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		inner.ServeHTTP(w, r)
	})
}
