package domain

import (
	"errors"
	"testing"
)

var todosLosRecursos = []Recurso{
	RecursoUsuarios, RecursoProductos, RecursoInventario, RecursoMovimientos,
	RecursoProveedores, RecursoAlmacenes, RecursoTransportes, RecursoEntregas, RecursoCompras,
}

func TestPuedePorRol(t *testing.T) {
	for _, recurso := range todosLosRecursos {
		for _, escribir := range []bool{false, true} {
			if !Puede(RolAdministrador, recurso, escribir) {
				t.Errorf("administrador deberia poder %s (escribir=%v)", recurso, escribir)
			}
			if got, want := Puede(RolAlmacenero, recurso, escribir), recurso != RecursoUsuarios; got != want {
				t.Errorf("almacenero %s (escribir=%v) = %v, se esperaba %v", recurso, escribir, got, want)
			}
			if got, want := Puede(RolRepartidor, recurso, escribir), recurso == RecursoEntregas && !escribir; got != want {
				t.Errorf("repartidor %s (escribir=%v) = %v, se esperaba %v", recurso, escribir, got, want)
			}
			if Puede(Rol("x"), recurso, escribir) {
				t.Errorf("un rol desconocido no deberia poder %s (escribir=%v)", recurso, escribir)
			}
		}
	}
}

func TestPuedeCambiarEstado(t *testing.T) {
	estados := []EstadoEntrega{Pendiente, Asignada, EnTransito, Entregada, Cancelada}
	for _, estado := range estados {
		if !PuedeCambiarEstado(RolAdministrador, estado) || !PuedeCambiarEstado(RolAlmacenero, estado) {
			t.Errorf("administrador y almacenero deberian poder pasar a %s", estado)
		}
		if got, want := PuedeCambiarEstado(RolRepartidor, estado), estado == Entregada; got != want {
			t.Errorf("repartidor -> %s = %v, se esperaba %v", estado, got, want)
		}
		if PuedeCambiarEstado(Rol("x"), estado) {
			t.Errorf("un rol desconocido no deberia pasar a %s", estado)
		}
	}
}

func esValidacion(err error) bool {
	var negocio *ErrorNegocio
	return errors.As(err, &negocio) && negocio.Tipo == ErrorValidacion
}

func TestSolicitudUsuarioNormalizar(t *testing.T) {
	s := SolicitudUsuario{Nombre: " Ana ", Correo: "  Ana@X.PE ", Clave: "12345678"}
	if err := s.Normalizar(true); err != nil {
		t.Fatalf("solicitud valida rechazada: %v", err)
	}
	if s.Correo != "ana@x.pe" || s.Nombre != "Ana" {
		t.Errorf("no se normalizo: %+v", s)
	}
	if s.Rol != RolAlmacenero {
		t.Errorf("rol por defecto = %q, se esperaba almacenero", s.Rol)
	}

	casos := map[string]SolicitudUsuario{
		"nombre vacio": {Nombre: " ", Correo: "a@x.pe", Clave: "12345678"},
		"rol invalido": {Nombre: "Ana", Correo: "a@x.pe", Rol: "jefe", Clave: "12345678"},
		"clave de 7":   {Nombre: "Ana", Correo: "a@x.pe", Clave: "1234567"},
		"correo malo":  {Nombre: "Ana", Correo: "ana", Clave: "12345678"},
	}
	for nombre, c := range casos {
		if err := c.Normalizar(true); !esValidacion(err) {
			t.Errorf("%s: se esperaba error de validacion, se obtuvo %v", nombre, err)
		}
	}

	sinClave := SolicitudUsuario{Nombre: "Ana", Correo: "a@x.pe", Rol: RolRepartidor}
	if err := sinClave.Normalizar(false); err != nil {
		t.Errorf("sin exigir clave no deberia fallar: %v", err)
	}
}

func TestValidarClave(t *testing.T) {
	if !esValidacion(ValidarClave("1234567")) {
		t.Error("una clave de 7 caracteres deberia rechazarse")
	}
	if err := ValidarClave("12345678"); err != nil {
		t.Errorf("una clave de 8 caracteres deberia aceptarse: %v", err)
	}
}

func TestComprasSoloAdministradorYAlmacenero(t *testing.T) {
	if !Puede(RolAlmacenero, RecursoCompras, true) || !Puede(RolAdministrador, RecursoCompras, true) {
		t.Error("almacenero y administrador deben poder gestionar compras")
	}
	if Puede(RolRepartidor, RecursoCompras, false) {
		t.Error("el repartidor no debe ver compras")
	}
}
