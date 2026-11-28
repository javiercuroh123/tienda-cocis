package domain

import (
	"strings"
	"unicode/utf8"
)

// Rol define qué puede hacer cada cuenta. Los permisos son fijos en el código.
type Rol string

const (
	RolAdministrador Rol = "administrador"
	RolAlmacenero    Rol = "almacenero"
	RolRepartidor    Rol = "repartidor"
)

func (r Rol) Valido() bool {
	return r == RolAdministrador || r == RolAlmacenero || r == RolRepartidor
}

// Recurso agrupa las rutas de la API sobre las que se decide un permiso.
type Recurso string

const (
	RecursoUsuarios    Recurso = "usuarios"
	RecursoProductos   Recurso = "productos"
	RecursoInventario  Recurso = "inventario"
	RecursoMovimientos Recurso = "movimientos"
	RecursoProveedores Recurso = "proveedores"
	RecursoAlmacenes   Recurso = "almacenes"
	RecursoTransportes Recurso = "transportes"
	RecursoEntregas    Recurso = "entregas"
	RecursoCompras     Recurso = "compras"
)

// Puede indica si un rol puede leer (escribir=false) o modificar un recurso.
//   - administrador: todo.
//   - almacenero: todo menos usuarios.
//   - repartidor: solo leer entregas (marcarlas entregadas lo decide PuedeCambiarEstado).
func Puede(rol Rol, recurso Recurso, escribir bool) bool {
	switch rol {
	case RolAdministrador:
		return true
	case RolAlmacenero:
		return recurso != RecursoUsuarios
	case RolRepartidor:
		return recurso == RecursoEntregas && !escribir
	}
	return false
}

// PuedeCambiarEstado indica si un rol puede pasar una entrega al estado indicado.
// El repartidor solo puede marcarla como entregada.
func PuedeCambiarEstado(rol Rol, hacia EstadoEntrega) bool {
	switch rol {
	case RolAdministrador, RolAlmacenero:
		return true
	case RolRepartidor:
		return hacia == Entregada
	}
	return false
}

const LargoMinimoClave = 8

func ValidarClave(clave string) error {
	if utf8.RuneCountInString(clave) < LargoMinimoClave {
		return Invalido("la contraseña debe tener al menos 8 caracteres")
	}
	return nil
}

// NormalizarCorreo es la forma en que se guardan y buscan los correos.
func NormalizarCorreo(correo string) string {
	return strings.ToLower(strings.TrimSpace(correo))
}

// SolicitudUsuario es lo que envía el administrador al crear o editar una cuenta.
// Activo nil significa "no cambiar" al editar (y activo al crear).
type SolicitudUsuario struct {
	Nombre string `json:"nombre"`
	Correo string `json:"correo"`
	Rol    Rol    `json:"rol"`
	Activo *bool  `json:"activo"`
	Clave  string `json:"clave"`
}

func (s *SolicitudUsuario) Normalizar(exigirClave bool) error {
	s.Nombre, s.Correo = strings.TrimSpace(s.Nombre), NormalizarCorreo(s.Correo)
	if s.Nombre == "" {
		return Invalido("el nombre es obligatorio")
	}
	if !strings.Contains(s.Correo, "@") {
		return Invalido("el correo no es valido")
	}
	if s.Rol == "" {
		s.Rol = RolAlmacenero
	}
	if !s.Rol.Valido() {
		return Invalido("el rol debe ser administrador, almacenero o repartidor")
	}
	if exigirClave {
		return ValidarClave(s.Clave)
	}
	return nil
}
