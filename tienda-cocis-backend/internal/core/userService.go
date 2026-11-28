package core

import (
	"errors"
	"tienda-cocis-backend/internal/domain"
	"tienda-cocis-backend/internal/ports"
)

func tipoNegocio(err error) (domain.TipoError, string, bool) {
	var negocio *domain.ErrorNegocio
	if errors.As(err, &negocio) {
		return negocio.Tipo, negocio.Mensaje, true
	}
	return 0, "", false
}

// ServicioUsuarios gestiona las cuentas de acceso con sus reglas: siempre debe quedar
// un administrador activo y nadie puede desactivarse ni borrarse a sí mismo.
type ServicioUsuarios struct {
	usuarios ports.UsuarioRepository
	sesiones ports.SesionRepository
}

func NuevoServicioUsuarios(usuarios ports.UsuarioRepository, sesiones ports.SesionRepository) ports.UserService {
	return &ServicioUsuarios{usuarios: usuarios, sesiones: sesiones}
}

func (s *ServicioUsuarios) Listar() ([]domain.Usuario, error) {
	return s.usuarios.ListarUsuarios()
}

func (s *ServicioUsuarios) Crear(solicitud domain.SolicitudUsuario) (*domain.Usuario, error) {
	if err := solicitud.Normalizar(true); err != nil {
		return nil, err
	}
	hash, err := cifrarClave(solicitud.Clave)
	if err != nil {
		return nil, err
	}
	usuario := domain.Usuario{
		IdUsuario: generarIdentificador("usr"),
		Nombre:    solicitud.Nombre,
		Correo:    solicitud.Correo,
		Rol:       solicitud.Rol,
		Activo:    solicitud.Activo == nil || *solicitud.Activo,
		ClaveHash: hash,
	}
	if err := s.usuarios.GuardarUsuario(usuario); err != nil {
		return nil, err
	}
	usuario.ClaveHash = ""
	return &usuario, nil
}

// dejaSinAdministrador indica si quitarle el rol o desactivar a "actual" dejaría el
// sistema sin administradores activos.
func (s *ServicioUsuarios) dejaSinAdministrador(actual *domain.Usuario) (bool, error) {
	if actual.Rol != domain.RolAdministrador || !actual.Activo {
		return false, nil
	}
	n, err := s.usuarios.ContarAdministradoresActivos()
	return n <= 1, err
}

func (s *ServicioUsuarios) Actualizar(idActor, idUsuario string, solicitud domain.SolicitudUsuario) (*domain.Usuario, error) {
	actual, err := s.usuarios.BuscarUsuario(idUsuario)
	if err != nil {
		return nil, err
	}
	if solicitud.Rol == "" {
		solicitud.Rol = actual.Rol
	}
	if err := solicitud.Normalizar(false); err != nil {
		return nil, err
	}
	activo := actual.Activo
	if solicitud.Activo != nil {
		activo = *solicitud.Activo
	}
	if idActor == idUsuario && !activo {
		return nil, domain.Conflicto("no puedes desactivar tu propia cuenta")
	}
	if solicitud.Rol != domain.RolAdministrador || !activo {
		ultimo, err := s.dejaSinAdministrador(actual)
		if err != nil {
			return nil, err
		}
		if ultimo {
			return nil, domain.Conflicto("debe quedar al menos un administrador activo")
		}
	}

	editado := domain.Usuario{IdUsuario: idUsuario, Nombre: solicitud.Nombre, Correo: solicitud.Correo, Rol: solicitud.Rol, Activo: activo}
	if err := s.usuarios.ModificarUsuario(editado); err != nil {
		return nil, err
	}
	if actual.Activo && !activo {
		if err := s.sesiones.BorrarSesionesDe(idUsuario); err != nil {
			return nil, err
		}
	}
	return &editado, nil
}

func (s *ServicioUsuarios) RestablecerClave(idUsuario, claveNueva string) error {
	if err := domain.ValidarClave(claveNueva); err != nil {
		return err
	}
	hash, err := cifrarClave(claveNueva)
	if err != nil {
		return err
	}
	if err := s.usuarios.CambiarClave(idUsuario, hash); err != nil {
		return err
	}
	return s.sesiones.BorrarSesionesDe(idUsuario)
}

func (s *ServicioUsuarios) Eliminar(idActor, idUsuario string) error {
	if idActor == idUsuario {
		return domain.Conflicto("no puedes eliminar tu propia cuenta")
	}
	actual, err := s.usuarios.BuscarUsuario(idUsuario)
	if err != nil {
		return err
	}
	ultimo, err := s.dejaSinAdministrador(actual)
	if err != nil {
		return err
	}
	if ultimo {
		return domain.Conflicto("debe quedar al menos un administrador activo")
	}
	return s.usuarios.BorrarUsuario(idUsuario) // sus sesiones se borran en cascada
}
