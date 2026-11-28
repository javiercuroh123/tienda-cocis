package inbound

import (
	"context"
	"net/http"
	"os"
	"strings"
	"tienda-cocis-backend/internal/domain"
	"tienda-cocis-backend/internal/ports"
	"time"
)

// NombreCookieSesion guarda el código de sesión. Es HttpOnly: el JavaScript de la página no lo lee.
const NombreCookieSesion = "cocis_sesion"

type claveContexto struct{}

// UsuarioDe devuelve el usuario de la sesión que resolvió ProtegerAPI.
func UsuarioDe(r *http.Request) (*domain.Usuario, bool) {
	u, ok := r.Context().Value(claveContexto{}).(*domain.Usuario)
	return u, ok
}

// recursoDe asocia cada prefijo de la API con el recurso sobre el que se decide el permiso.
var recursos = []struct {
	prefijo string
	recurso domain.Recurso
}{
	{"/api/products", domain.RecursoProductos},
	{"/api/inventory", domain.RecursoInventario},
	{"/api/movements", domain.RecursoMovimientos},
	{"/api/suppliers", domain.RecursoProveedores},
	{"/api/warehouses", domain.RecursoAlmacenes},
	{"/api/transports", domain.RecursoTransportes},
	{"/api/deliveries", domain.RecursoEntregas},
	{"/api/purchase-orders", domain.RecursoCompras},
	{"/api/users", domain.RecursoUsuarios},
}

func recursoDe(ruta string) (domain.Recurso, bool) {
	for _, r := range recursos {
		if ruta == r.prefijo || strings.HasPrefix(ruta, r.prefijo+"/") {
			return r.recurso, true
		}
	}
	return "", false
}

func esPublica(r *http.Request) bool {
	return (r.Method == http.MethodGet && r.URL.Path == "/api/health") ||
		(r.Method == http.MethodPost && r.URL.Path == "/api/auth/login")
}

// esCambioDeEstado identifica POST /api/deliveries/{id}/estado: el permiso lo decide el
// handler según el estado pedido (el repartidor solo puede marcar "entregada").
func esCambioDeEstado(r *http.Request) bool {
	return r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/deliveries/") &&
		strings.HasSuffix(r.URL.Path, "/estado")
}

// ProtegerAPI exige JSON en las escrituras, resuelve la sesión y aplica domain.Puede.
// Solo GET /api/health y POST /api/auth/login son públicas.
func ProtegerAPI(siguiente http.Handler, auth ports.AuthService) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			siguiente.ServeHTTP(w, r)
			return
		}
		// Un formulario de otro sitio no puede enviar JSON sin preflight: freno contra CSRF.
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodDelete:
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				responderError(w, http.StatusUnsupportedMediaType, "se requiere JSON")
				return
			}
		}
		if esPublica(r) {
			siguiente.ServeHTTP(w, r)
			return
		}

		var token string
		if c, err := r.Cookie(NombreCookieSesion); err == nil {
			token = c.Value
		}
		usuario, err := auth.UsuarioDeSesion(token)
		if err != nil {
			responderErrorDe(w, domain.NoAutorizado("inicia sesión para continuar"), http.StatusUnauthorized)
			return
		}

		if recurso, ok := recursoDe(r.URL.Path); ok {
			escribir := r.Method != http.MethodGet && !esCambioDeEstado(r)
			if !domain.Puede(usuario.Rol, recurso, escribir) {
				responderError(w, http.StatusForbidden, "no tienes permiso para esta acción")
				return
			}
		}
		siguiente.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), claveContexto{}, usuario)))
	})
}

// usuarioODenegar devuelve el usuario de la sesión o responde 401.
func usuarioODenegar(w http.ResponseWriter, r *http.Request) (*domain.Usuario, bool) {
	u, ok := UsuarioDe(r)
	if !ok {
		responderError(w, http.StatusUnauthorized, "inicia sesión para continuar")
	}
	return u, ok
}

func cookieSegura(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" || os.Getenv("COOKIE_SECURE") == "true"
}

func ponerCookie(w http.ResponseWriter, r *http.Request, valor string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     NombreCookieSesion,
		Value:    valor,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   cookieSegura(r),
		SameSite: http.SameSiteLaxMode,
	})
}

// RegistrarSalud expone GET /api/health para los healthchecks (no exige sesión).
func RegistrarSalud(mux *http.ServeMux, ping func() error) {
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		if err := ping(); err != nil {
			responderJSON(w, http.StatusServiceUnavailable, map[string]string{"estado": "sin base de datos"})
			return
		}
		responderJSON(w, http.StatusOK, map[string]string{"estado": "ok"})
	})
}

// RegistrarAuth expone el inicio y cierre de sesión, la sesión actual y el cambio de contraseña.
func RegistrarAuth(mux *http.ServeMux, auth ports.AuthService) {
	mux.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var entrada struct {
			Correo string `json:"correo"`
			Clave  string `json:"clave"`
		}
		if !decodificar(w, r, &entrada) {
			return
		}
		token, usuario, err := auth.IniciarSesion(entrada.Correo, entrada.Clave)
		if err != nil {
			responderErrorDe(w, err, http.StatusInternalServerError)
			return
		}
		ponerCookie(w, r, token, int(12*time.Hour/time.Second))
		responderJSON(w, http.StatusOK, usuario)
	})
	mux.HandleFunc("POST /api/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(NombreCookieSesion); err == nil {
			if err := auth.CerrarSesion(c.Value); err != nil {
				responderErrorDe(w, err, http.StatusInternalServerError)
				return
			}
		}
		ponerCookie(w, r, "", -1)
		responderJSON(w, http.StatusOK, map[string]string{"mensaje": "sesión cerrada"})
	})
	mux.HandleFunc("GET /api/auth/me", func(w http.ResponseWriter, r *http.Request) {
		if u, ok := usuarioODenegar(w, r); ok {
			responderJSON(w, http.StatusOK, u)
		}
	})
	mux.HandleFunc("PUT /api/auth/password", func(w http.ResponseWriter, r *http.Request) {
		u, ok := usuarioODenegar(w, r)
		if !ok {
			return
		}
		var entrada struct {
			ClaveActual string `json:"claveActual"`
			ClaveNueva  string `json:"claveNueva"`
		}
		if !decodificar(w, r, &entrada) {
			return
		}
		if err := auth.CambiarClave(u.IdUsuario, entrada.ClaveActual, entrada.ClaveNueva); err != nil {
			responderErrorDe(w, err, http.StatusInternalServerError)
			return
		}
		responderJSON(w, http.StatusOK, map[string]string{"mensaje": "contraseña actualizada"})
	})
}
