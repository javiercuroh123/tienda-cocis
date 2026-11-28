package domain

import (
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

// EstadoOrden sigue la misma versión básica del patrón State que las entregas:
// un tipo de estado y una tabla de transiciones permitidas.
//
// Stock: solo pasar a Recibida mueve stock (una entrada por línea en el almacén de destino).
type EstadoOrden string

const (
	OrdenBorrador  EstadoOrden = "borrador"
	OrdenEnviada   EstadoOrden = "enviada"
	OrdenRecibida  EstadoOrden = "recibida"
	OrdenCancelada EstadoOrden = "cancelada"
)

var transicionesOrden = map[EstadoOrden][]EstadoOrden{
	OrdenBorrador: {OrdenEnviada, OrdenCancelada},
	OrdenEnviada:  {OrdenRecibida, OrdenCancelada},
}

// Siguientes devuelve los estados alcanzables (la interfaz los usa para mostrar acciones).
func (e EstadoOrden) Siguientes() []EstadoOrden {
	if s := transicionesOrden[e]; s != nil {
		return s
	}
	return []EstadoOrden{}
}

func ValidarTransicionOrden(actual, nuevo EstadoOrden) error {
	for _, permitido := range transicionesOrden[actual] {
		if permitido == nuevo {
			return nil
		}
	}
	return Conflicto("transicion no permitida: " + string(actual) + " -> " + string(nuevo))
}

type DetalleOrden struct {
	IdProducto     string  `json:"idProducto"`
	NombreProducto string  `json:"nombreProducto,omitempty"`
	Cantidad       int     `json:"cantidad"`
	PrecioCompra   float64 `json:"precioCompra"`
	Subtotal       float64 `json:"subtotal"` // calculado: cantidad x precio
}

type OrdenCompra struct {
	IdOrden                string         `json:"idOrden"`
	Numero                 int            `json:"numero"` // correlativo; la interfaz lo muestra como OC-0001
	IdProveedor            string         `json:"idProveedor"`
	NombreProveedor        string         `json:"nombreProveedor,omitempty"`
	TelefonoProveedor      string         `json:"telefonoProveedor,omitempty"`
	IdAlmacen              string         `json:"idAlmacen"` // almacén de destino: aquí entra el stock
	NombreAlmacen          string         `json:"nombreAlmacen,omitempty"`
	Estado                 EstadoOrden    `json:"estado"`
	Siguientes             []EstadoOrden  `json:"siguientes"`
	FechaCreacion          time.Time      `json:"fechaCreacion"`
	FechaEsperada          string         `json:"fechaEsperada"` // AAAA-MM-DD o "" si no se indicó
	Nota                   string         `json:"nota"`
	IdUsuario              string         `json:"idUsuario"` // quien la creó
	NombreUsuario          string         `json:"nombreUsuario,omitempty"`
	FechaRecepcion         *time.Time     `json:"fechaRecepcion"`
	NombreUsuarioRecepcion string         `json:"nombreUsuarioRecepcion,omitempty"`
	Detalles               []DetalleOrden `json:"detalles"`
	Total                  float64        `json:"total"` // calculado, no se guarda
}

// SolicitudEstadoOrden es la orden de cambio de estado. IdUsuario es el responsable
// de la recepción; lo pone el servidor desde la sesión.
type SolicitudEstadoOrden struct {
	Estado    EstadoOrden `json:"estado"`
	IdUsuario string      `json:"idUsuario"`
}

const largoMaximoNota = 250

func (o *OrdenCompra) Normalizar() error {
	o.IdProveedor, o.IdAlmacen = strings.TrimSpace(o.IdProveedor), strings.TrimSpace(o.IdAlmacen)
	o.FechaEsperada, o.Nota = strings.TrimSpace(o.FechaEsperada), strings.TrimSpace(o.Nota)
	if o.IdProveedor == "" || o.IdAlmacen == "" {
		return Invalido("el proveedor y el almacen de destino son obligatorios")
	}
	if o.FechaEsperada != "" {
		if _, err := time.Parse("2006-01-02", o.FechaEsperada); err != nil {
			return Invalido("la fecha esperada debe tener el formato AAAA-MM-DD")
		}
	}
	if utf8.RuneCountInString(o.Nota) > largoMaximoNota {
		return Invalido("la nota admite hasta 250 caracteres")
	}
	if len(o.Detalles) == 0 {
		return Invalido("la orden necesita al menos un producto")
	}
	vistos := map[string]bool{}
	for i := range o.Detalles {
		d := &o.Detalles[i]
		d.IdProducto = strings.TrimSpace(d.IdProducto)
		if d.IdProducto == "" || d.Cantidad <= 0 {
			return Invalido("cada producto necesita una cantidad mayor a cero")
		}
		if d.PrecioCompra < 0 {
			return Invalido("el precio de compra no puede ser negativo")
		}
		if vistos[d.IdProducto] {
			return Invalido("un producto aparece dos veces en la orden")
		}
		vistos[d.IdProducto] = true
	}
	return nil
}

func redondear(valor float64) float64 { return math.Round(valor*100) / 100 }

// CalcularTotales completa los campos derivados: subtotales, total y estados siguientes.
func (o *OrdenCompra) CalcularTotales() {
	if o.Detalles == nil {
		o.Detalles = []DetalleOrden{}
	}
	total := 0.0
	for i := range o.Detalles {
		o.Detalles[i].Subtotal = redondear(float64(o.Detalles[i].Cantidad) * o.Detalles[i].PrecioCompra)
		total += o.Detalles[i].Subtotal
	}
	o.Total = redondear(total)
	o.Siguientes = o.Estado.Siguientes()
}
