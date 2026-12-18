package web

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"avalancha/internal/store"
)

const (
	sessionCookie = "avs" // token de sesion (HttpOnly)
	nameCookie    = "avn" // ultimo nombre usado, para prellenar el formulario
	cookieMaxAge  = 30 * 24 * 60 * 60
	tokenBytes    = 32
	maxFormBytes  = 1 << 16
)

type ctxKey int

const sessionKey ctxKey = 1

// sessionFrom devuelve la sesion que withSession dejo en el contexto.
func sessionFrom(r *http.Request) store.Session {
	sess, _ := r.Context().Value(sessionKey).(store.Session)
	return sess
}

// hashToken devuelve el sha256 en hex del token: es lo unico que va a la BD.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// newToken genera un token aleatorio de 32 bytes en base64url sin relleno.
func newToken() string {
	b := make([]byte, tokenBytes)
	_, _ = rand.Read(b) // crypto/rand.Read no falla (aborta el proceso si no hay entropia)
	return base64.RawURLEncoding.EncodeToString(b)
}

// withSession asegura que la peticion tenga una sesion valida: si la cookie
// falta o no corresponde a ninguna sesion, crea una nueva y la envia.
func (s *Server) withSession(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess, ok, err := s.loadSession(r)
		if err != nil {
			s.log.Printf("web: cargar sesion: %v", err)
			http.Error(w, "error interno", http.StatusInternalServerError)
			return
		}
		if !ok {
			sess, err = s.newSession(w, r)
			if err != nil {
				s.log.Printf("web: crear sesion: %v", err)
				http.Error(w, "error interno", http.StatusInternalServerError)
				return
			}
		}
		h(w, r.WithContext(context.WithValue(r.Context(), sessionKey, sess)))
	})
}

// loadSession busca la sesion de la cookie. ok=false si no hay sesion valida.
func (s *Server) loadSession(r *http.Request) (store.Session, bool, error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return store.Session{}, false, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil || len(raw) != tokenBytes {
		return store.Session{}, false, nil
	}
	sess, err := s.st.GetSessionByTokenHash(r.Context(), hashToken(c.Value))
	if errors.Is(err, store.ErrNotFound) {
		return store.Session{}, false, nil
	}
	if err != nil {
		return store.Session{}, false, err
	}
	return sess, true, nil
}

// newSession crea una sesion nueva en la BD y envia la cookie.
func (s *Server) newSession(w http.ResponseWriter, r *http.Request) (store.Session, error) {
	var lastErr error
	for range 3 {
		token := newToken()
		sess, err := s.st.CreateSession(r.Context(), hashToken(token))
		if errors.Is(err, store.ErrConflict) {
			lastErr = err
			continue
		}
		if err != nil {
			return store.Session{}, err
		}
		http.SetCookie(w, &http.Cookie{
			Name:     sessionCookie,
			Value:    token,
			Path:     "/",
			MaxAge:   cookieMaxAge,
			HttpOnly: true,
			Secure:   s.opts.Secure,
			SameSite: http.SameSiteLaxMode,
		})
		return sess, nil
	}
	return store.Session{}, lastErr
}

// rememberName guarda el ultimo nombre valido para prellenar el formulario.
func (s *Server) rememberName(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{
		Name:     nameCookie,
		Value:    url.QueryEscape(name),
		Path:     "/",
		MaxAge:   cookieMaxAge,
		HttpOnly: true,
		Secure:   s.opts.Secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// rememberedName lee el nombre recordado (vacio si falta o es invalido).
func rememberedName(r *http.Request) string {
	c, err := r.Cookie(nameCookie)
	if err != nil {
		return ""
	}
	v, err := url.QueryUnescape(c.Value)
	if err != nil {
		return ""
	}
	name, err := parseName(v)
	if err != nil {
		return ""
	}
	return name
}

// checkOrigin es la proteccion CSRF: en todo metodo que no sea GET/HEAD exige
// que Origin (si viene) coincida con el Host, y rechaza Sec-Fetch-Site
// cross-site. Ademas limita el tamano del cuerpo.
func (s *Server) checkOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if origin := r.Header.Get("Origin"); origin != "" {
				u, err := url.Parse(origin)
				if err != nil || u.Host == "" || !strings.EqualFold(u.Host, r.Host) {
					s.log.Printf("web: origen rechazado %q para host %q en %s", origin, r.Host, r.URL.Path)
					http.Error(w, "origen no permitido", http.StatusForbidden)
					return
				}
			}
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				http.Error(w, "origen no permitido", http.StatusForbidden)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
		}
		next.ServeHTTP(w, r)
	})
}
