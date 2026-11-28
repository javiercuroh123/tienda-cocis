package inbound

import (
	"net/http"
	"tienda-cocis-backend/internal/domain"
	"tienda-cocis-backend/internal/ports"
)

// RegistrarUsuarios expone la gestión de cuentas. ProtegerAPI ya exige rol administrador.
func RegistrarUsuarios(mux *http.ServeMux, servicio ports.UserService) {
	mux.HandleFunc("GET /api/users", func(w http.ResponseWriter, r *http.Request) {
		lista, err := servicio.Listar()
		if err != nil {
			responderErrorDe(w, err, http.StatusInternalServerError)
			return
		}
		responderJSON(w, http.StatusOK, lista)
	})
	mux.HandleFunc("POST /api/users", func(w http.ResponseWriter, r *http.Request) {
		var entrada domain.SolicitudUsuario
		if !decodificar(w, r, &entrada) {
			return
		}
		creado, err := servicio.Crear(entrada)
		if err != nil {
			responderErrorDe(w, err, http.StatusInternalServerError)
			return
		}
		responderJSON(w, http.StatusCreated, creado)
	})
	mux.HandleFunc("PUT /api/users/{id}", func(w http.ResponseWriter, r *http.Request) {
		actor, ok := usuarioODenegar(w, r)
		if !ok {
			return
		}
		var entrada domain.SolicitudUsuario
		if !decodificar(w, r, &entrada) {
			return
		}
		editado, err := servicio.Actualizar(actor.IdUsuario, r.PathValue("id"), entrada)
		if err != nil {
			responderErrorDe(w, err, http.StatusInternalServerError)
			return
		}
		responderJSON(w, http.StatusOK, editado)
	})
	mux.HandleFunc("PUT /api/users/{id}/password", func(w http.ResponseWriter, r *http.Request) {
		var entrada struct {
			ClaveNueva string `json:"claveNueva"`
		}
		if !decodificar(w, r, &entrada) {
			return
		}
		if err := servicio.RestablecerClave(r.PathValue("id"), entrada.ClaveNueva); err != nil {
			responderErrorDe(w, err, http.StatusInternalServerError)
			return
		}
		responderJSON(w, http.StatusOK, map[string]string{"mensaje": "contraseña restablecida"})
	})
	mux.HandleFunc("DELETE /api/users/{id}", func(w http.ResponseWriter, r *http.Request) {
		actor, ok := usuarioODenegar(w, r)
		if !ok {
			return
		}
		if err := servicio.Eliminar(actor.IdUsuario, r.PathValue("id")); err != nil {
			responderErrorDe(w, err, http.StatusInternalServerError)
			return
		}
		responderJSON(w, http.StatusOK, map[string]string{"mensaje": "usuario eliminado"})
	})
}
