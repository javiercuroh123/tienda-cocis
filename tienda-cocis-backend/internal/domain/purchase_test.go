package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestTransicionesDeOrden(t *testing.T) {
	permitidas := [][2]EstadoOrden{{OrdenBorrador, OrdenEnviada}, {OrdenBorrador, OrdenCancelada},
		{OrdenEnviada, OrdenRecibida}, {OrdenEnviada, OrdenCancelada}}
	for _, p := range permitidas {
		if err := ValidarTransicionOrden(p[0], p[1]); err != nil {
			t.Errorf("%v: %v", p, err)
		}
	}
	prohibidas := [][2]EstadoOrden{{OrdenBorrador, OrdenRecibida}, {OrdenRecibida, OrdenCancelada},
		{OrdenCancelada, OrdenEnviada}, {OrdenEnviada, OrdenBorrador}}
	for _, p := range prohibidas {
		err := ValidarTransicionOrden(p[0], p[1])
		var negocio *ErrorNegocio
		if !errors.As(err, &negocio) || negocio.Tipo != ErrorConflicto {
			t.Errorf("%v deberia rechazarse con conflicto, se obtuvo %v", p, err)
		}
	}
	if s := OrdenRecibida.Siguientes(); s == nil || len(s) != 0 {
		t.Errorf("recibida.Siguientes() = %v", s)
	}
}

func TestNormalizarOrdenValidaCamposYLineas(t *testing.T) {
	base := func() OrdenCompra {
		return OrdenCompra{IdProveedor: " prov-1 ", IdAlmacen: "alm-principal", FechaEsperada: "2026-12-05",
			Detalles: []DetalleOrden{{IdProducto: "prod-004", Cantidad: 4, PrecioCompra: 28}}}
	}
	o := base()
	if err := o.Normalizar(); err != nil || o.IdProveedor != "prov-1" {
		t.Fatalf("valida: %v %q", err, o.IdProveedor)
	}
	casos := map[string]func(*OrdenCompra){
		"sin proveedor":   func(o *OrdenCompra) { o.IdProveedor = "" },
		"sin almacen":     func(o *OrdenCompra) { o.IdAlmacen = " " },
		"fecha invalida":  func(o *OrdenCompra) { o.FechaEsperada = "05/12/2026" },
		"nota larga":      func(o *OrdenCompra) { o.Nota = strings.Repeat("ñ", 251) },
		"sin lineas":      func(o *OrdenCompra) { o.Detalles = nil },
		"cantidad cero":   func(o *OrdenCompra) { o.Detalles[0].Cantidad = 0 },
		"precio negativo": func(o *OrdenCompra) { o.Detalles[0].PrecioCompra = -1 },
		"repetido":        func(o *OrdenCompra) { o.Detalles = append(o.Detalles, o.Detalles[0]) },
	}
	for nombre, romper := range casos {
		o := base()
		romper(&o)
		var negocio *ErrorNegocio
		if err := o.Normalizar(); !errors.As(err, &negocio) || negocio.Tipo != ErrorValidacion {
			t.Errorf("%s: %v", nombre, err)
		}
	}
	notaJusta := base()
	notaJusta.Nota = strings.Repeat("ñ", 250)
	if err := notaJusta.Normalizar(); err != nil {
		t.Errorf("nota de 250 caracteres: %v", err)
	}
	sinFecha := base()
	sinFecha.FechaEsperada = "  "
	if err := sinFecha.Normalizar(); err != nil || sinFecha.FechaEsperada != "" {
		t.Errorf("fecha vacia: %v %q", err, sinFecha.FechaEsperada)
	}
}

func TestCalcularTotalesRedondeaADosDecimales(t *testing.T) {
	o := OrdenCompra{Estado: OrdenBorrador, Detalles: []DetalleOrden{
		{IdProducto: "a", Cantidad: 3, PrecioCompra: 4.5}, {IdProducto: "b", Cantidad: 3, PrecioCompra: 0.1}}}
	o.CalcularTotales()
	if o.Detalles[0].Subtotal != 13.5 || o.Detalles[1].Subtotal != 0.3 || o.Total != 13.8 {
		t.Fatalf("%+v total=%v", o.Detalles, o.Total)
	}
	if len(o.Siguientes) != 2 {
		t.Errorf("siguientes = %v", o.Siguientes)
	}
	vacia := OrdenCompra{Estado: OrdenRecibida}
	vacia.CalcularTotales()
	if vacia.Detalles == nil || vacia.Siguientes == nil || vacia.Total != 0 {
		t.Errorf("orden sin lineas: %+v", vacia)
	}
}
