package domain

import (
	"strings"
	"time"
)

// EstadoEntrega implementa una versión básica del patrón State: un tipo de estado
// y una tabla de transiciones permitidas.
//
// Stock: pasar a En tránsito descuenta los productos del almacén de la entrega, y
// cancelar una entrega En tránsito (devolución) los vuelve a ingresar.
type EstadoEntrega string

const (
	Pendiente  EstadoEntrega = "pendiente"
	Asignada   EstadoEntrega = "asignada"
	EnTransito EstadoEntrega = "en_transito"
	Entregada  EstadoEntrega = "entregada"
	Cancelada  EstadoEntrega = "cancelada"
)

var transiciones = map[EstadoEntrega][]EstadoEntrega{
	Pendiente:  {Asignada, Cancelada},
	Asignada:   {EnTransito, Cancelada},
	EnTransito: {Entregada, Cancelada},
}

// MueveStock indica si la transición genera movimientos de inventario.
func MueveStock(actual, nuevo EstadoEntrega) bool {
	return nuevo == EnTransito || (actual == EnTransito && nuevo == Cancelada)
}

// Siguientes devuelve los estados alcanzables (la interfaz los usa para mostrar acciones).
func (e EstadoEntrega) Siguientes() []EstadoEntrega {
	if s := transiciones[e]; s != nil {
		return s
	}
	return []EstadoEntrega{}
}

func ValidarTransicion(actual, nuevo EstadoEntrega) error {
	for _, permitido := range transiciones[actual] {
		if permitido == nuevo {
			return nil
		}
	}
	return Conflicto("transicion no permitida: " + string(actual) + " -> " + string(nuevo))
}

type DetalleEntrega struct {
	IdProducto     string `json:"idProducto"`
	NombreProducto string `json:"nombreProducto,omitempty"`
	Cantidad       int    `json:"cantidad"`
	// Disponible es el stock actual del producto en el almacén de la entrega (solo lectura).
	Disponible int `json:"disponible"`
}

type Entrega struct {
	IdEntrega     string           `json:"idEntrega"`
	IdTransporte  *string          `json:"idTransporte"`
	Placa         string           `json:"placa,omitempty"`
	IdAlmacen     string           `json:"idAlmacen"` // almacén de origen: de aquí sale el stock
	NombreAlmacen string           `json:"nombreAlmacen,omitempty"`
	Destinatario  string           `json:"destinatario"`
	Direccion     string           `json:"direccion"`
	Fecha         string           `json:"fecha"` // AAAA-MM-DD
	Estado        EstadoEntrega    `json:"estado"`
	Siguientes    []EstadoEntrega  `json:"siguientes"`
	Detalles      []DetalleEntrega `json:"detalles"`
}

// SolicitudEstado es la orden de cambio de estado. IdTransporte se usa al asignar;
// IdUsuario es el responsable de los movimientos al despachar o devolver.
type SolicitudEstado struct {
	Estado       EstadoEntrega `json:"estado"`
	IdTransporte string        `json:"idTransporte"`
	IdUsuario    string        `json:"idUsuario"`
}

func ValidarDetalles(detalles []DetalleEntrega) error {
	if len(detalles) == 0 {
		return Invalido("la entrega necesita al menos un producto")
	}
	vistos := map[string]bool{}
	for _, d := range detalles {
		if d.IdProducto == "" || d.Cantidad <= 0 {
			return Invalido("cada producto necesita una cantidad mayor a cero")
		}
		if vistos[d.IdProducto] {
			return Invalido("un producto aparece dos veces en la entrega")
		}
		vistos[d.IdProducto] = true
	}
	return nil
}

func (e *Entrega) Normalizar() error {
	e.Destinatario, e.Direccion = strings.TrimSpace(e.Destinatario), strings.TrimSpace(e.Direccion)
	e.IdAlmacen = strings.TrimSpace(e.IdAlmacen)
	if e.Destinatario == "" || e.Direccion == "" {
		return Invalido("el destinatario y la direccion son obligatorios")
	}
	if e.IdAlmacen == "" {
		return Invalido("el almacen de origen es obligatorio")
	}
	if _, err := time.Parse("2006-01-02", e.Fecha); err != nil {
		return Invalido("la fecha debe tener el formato AAAA-MM-DD")
	}
	return ValidarDetalles(e.Detalles)
}
