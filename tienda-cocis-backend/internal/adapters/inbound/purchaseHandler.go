package inbound

import (
	"net/http"
	"tienda-cocis-backend/internal/domain"
	"tienda-cocis-backend/internal/ports"
)

// RegistrarCompras expone las órdenes de compra. Quien crea la orden y quien la recibe
// salen de la sesión, aunque el cuerpo traiga otro idUsuario.
func RegistrarCompras(mux *http.ServeMux, servicio ports.PurchaseService) {
	responder := func(w http.ResponseWriter, datos any, err error, codigo int) {
		if err != nil {
			responderErrorDe(w, err, http.StatusInternalServerError)
			return
		}
		responderJSON(w, codigo, datos)
	}

	mux.HandleFunc("GET /api/purchase-orders", func(w http.ResponseWriter, r *http.Request) {
		lista, err := servicio.Listar()
		responder(w, lista, err, http.StatusOK)
	})
	mux.HandleFunc("GET /api/purchase-orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		orden, err := servicio.Obtener(r.PathValue("id"))
		responder(w, orden, err, http.StatusOK)
	})
	mux.HandleFunc("POST /api/purchase-orders", func(w http.ResponseWriter, r *http.Request) {
		usuario, ok := usuarioODenegar(w, r)
		if !ok {
			return
		}
		var entrada domain.OrdenCompra
		if !decodificar(w, r, &entrada) {
			return
		}
		entrada.IdUsuario = usuario.IdUsuario
		creada, err := servicio.Crear(entrada)
		responder(w, creada, err, http.StatusCreated)
	})
	mux.HandleFunc("PUT /api/purchase-orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		var entrada domain.OrdenCompra
		if !decodificar(w, r, &entrada) {
			return
		}
		orden, err := servicio.Actualizar(r.PathValue("id"), entrada)
		responder(w, orden, err, http.StatusOK)
	})
	mux.HandleFunc("DELETE /api/purchase-orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		err := servicio.Eliminar(r.PathValue("id"))
		responder(w, map[string]string{"mensaje": "orden eliminada"}, err, http.StatusOK)
	})
	mux.HandleFunc("POST /api/purchase-orders/{id}/estado", func(w http.ResponseWriter, r *http.Request) {
		usuario, ok := usuarioODenegar(w, r)
		if !ok {
			return
		}
		var entrada domain.SolicitudEstadoOrden
		if !decodificar(w, r, &entrada) {
			return
		}
		entrada.IdUsuario = usuario.IdUsuario // el responsable es quien inició sesión
		orden, err := servicio.CambiarEstado(r.PathValue("id"), entrada)
		responder(w, orden, err, http.StatusOK)
	})
}
