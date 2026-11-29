package common

import (
	"context"
	"log"
	"net/http"
	"strings"
)

type ctxKey int

const (
	ctxKeyAuth ctxKey = iota
)

type AuthConfig struct {
	Enabled     bool     `json:"enabled"`
	APIKeys     []string `json:"api_keys"`
	TokenHeader string   `json:"token_header"`
	AuthPaths   []string `json:"include_paths"`
}

func MiddlewareAuth(cfg AuthConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return auth(cfg, next)
	}
}

func auth(cfg AuthConfig, next http.Handler) http.Handler {
	if !cfg.Enabled {
		return next
	}

	includePrefixes := make([]string, len(cfg.AuthPaths))
	for i, path := range cfg.AuthPaths {
		if !strings.HasSuffix(path, "/") {
			path += "/"
		}
		includePrefixes[i] = path
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// skip auth for CORS preflight
		if r.Method == "OPTIONS" {
			next.ServeHTTP(w, r)
			return
		}

		path := r.URL.Path
		if !strings.HasSuffix(path, "/") {
			path += "/"
		}
		needAuth := false
		for _, prefix := range includePrefixes {
			if strings.HasPrefix(path, prefix) {
				needAuth = true
			}
		}
		if !needAuth {
			next.ServeHTTP(w, r)
			return
		}

		// 1. header
		tokenHeader := cfg.TokenHeader
		authToken := ""
		if tokenHeader != "" {

		}

		if authToken == "" {
			authToken = r.Header.Get("Authorization")
			s := strings.SplitN(authToken, " ", 2)
			if len(s) == 2 && s[0] == "Bearer" {
				authToken = s[1]
			}
		}

		// 2. query para
		if authToken == "" {
			authToken = r.URL.Query().Get("token")
		}

		// 3. wps web office
		if authToken == "" {
			authToken = r.Header.Get("X-WebOffice-Token")
			log.Printf("X-WebOffice-Token: %s", authToken)
		}

		valid := authToken != ""
		for _, key := range cfg.APIKeys {
			if authToken == key || key == "*" {
				valid = true
				break
			}
		}

		if !valid {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error": "Unauthed Call."}`))
			return
		}

		ctx := context.WithValue(r.Context(), ctxKeyAuth, authToken)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func MiddlewareCORS(allowOrigins ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestOrigin := r.Header.Get("Origin")
			allowOrigin := ""
			for _, o := range allowOrigins {
				if o == requestOrigin || o == "*" {
					allowOrigin = requestOrigin
					break
				}
			}
			if allowOrigin != "" {
				w.Header().Set("Access-Control-Allow-Origin", allowOrigin)
				//w.Header().Set("Access-Control-Allow-Headers", "authorization, Content-Type, Origin, Accept")
				w.Header().Set("Access-Control-Allow-Headers", "*")
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Methods", "COPY, DELETE, GET, HEAD, LOCK, MKCOL, MOVE, OPTIONS, POST, PROPFIND, PROPPATCH, PUT, TRACE, UNLOCK")
				w.Header().Set("Access-Control-Max-Age", "86400")
			}

			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func CtxGetAuth(ctx context.Context) interface{} {
	return ctx.Value(ctxKeyAuth)
}
