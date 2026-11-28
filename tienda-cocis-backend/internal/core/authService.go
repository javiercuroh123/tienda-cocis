package core

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"tienda-cocis-backend/internal/domain"
	"tienda-cocis-backend/internal/ports"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// DuracionSesion es el vencimiento fijo de una sesión (sin renovación).
const DuracionSesion = 12 * time.Hour

// costoBcrypt es una variable para que las pruebas usen bcrypt.MinCost.
var costoBcrypt = bcrypt.DefaultCost

const errorCredenciales = "correo o contraseña incorrectos"

// hashToken es lo único que se guarda del código de sesión.
func hashToken(token string) string {
	suma := sha256.Sum256([]byte(token))
	return hex.EncodeToString(suma[:])
}

func cifrarClave(clave string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(clave), costoBcrypt)
	return string(hash), err
}

func claveCorrecta(hash, clave string) bool {
	return hash != "" && bcrypt.CompareHashAndPassword([]byte(hash), []byte(clave)) == nil
}

// ServicioAuth implementa el inicio y cierre de sesión con sesiones guardadas en la base.
type ServicioAuth struct {
	usuarios ports.UsuarioRepository
	sesiones ports.SesionRepository
	ahora    func() time.Time
}

func NuevoServicioAuth(usuarios ports.UsuarioRepository, sesiones ports.SesionRepository, ahora func() time.Time) ports.AuthService {
	return &ServicioAuth{usuarios: usuarios, sesiones: sesiones, ahora: ahora}
}

func (s *ServicioAuth) IniciarSesion(correo, clave string) (string, *domain.Usuario, error) {
	usuario, err := s.usuarios.BuscarPorCorreo(domain.NormalizarCorreo(correo))
	if err != nil {
		if tipo, _, _ := tipoNegocio(err); tipo == domain.ErrorNoEncontrado {
			return "", nil, domain.NoAutorizado(errorCredenciales)
		}
		return "", nil, err
	}
	// Mismo mensaje para clave incorrecta, cuenta inactiva o sin contraseña.
	if !usuario.Activo || !claveCorrecta(usuario.ClaveHash, clave) {
		return "", nil, domain.NoAutorizado(errorCredenciales)
	}

	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", nil, err
	}
	token := base64.RawURLEncoding.EncodeToString(bytes)
	ahora := s.ahora()
	if err := s.sesiones.BorrarVencidas(ahora); err != nil {
		return "", nil, err
	}
	if err := s.sesiones.CrearSesion(hashToken(token), usuario.IdUsuario, ahora, ahora.Add(DuracionSesion)); err != nil {
		return "", nil, err
	}
	usuario.ClaveHash = ""
	return token, usuario, nil
}

func (s *ServicioAuth) CerrarSesion(token string) error {
	if token == "" {
		return nil
	}
	return s.sesiones.BorrarSesion(hashToken(token))
}

func (s *ServicioAuth) UsuarioDeSesion(token string) (*domain.Usuario, error) {
	if token == "" {
		return nil, domain.NoAutorizado("inicia sesión para continuar")
	}
	return s.sesiones.UsuarioDeSesion(hashToken(token), s.ahora())
}

func (s *ServicioAuth) CambiarClave(idUsuario, claveActual, claveNueva string) error {
	usuario, err := s.usuarios.BuscarUsuario(idUsuario)
	if err != nil {
		return err
	}
	conClave, err := s.usuarios.BuscarPorCorreo(usuario.Correo)
	if err != nil {
		return err
	}
	if !claveCorrecta(conClave.ClaveHash, claveActual) {
		return domain.Invalido("la contraseña actual no es correcta")
	}
	if err := domain.ValidarClave(claveNueva); err != nil {
		return err
	}
	hash, err := cifrarClave(claveNueva)
	if err != nil {
		return err
	}
	return s.usuarios.CambiarClave(idUsuario, hash)
}

// IdAdministradorInicial es la cuenta que crea la migración 001.
const IdAdministradorInicial = "usr-admin"

func (s *ServicioAuth) AsegurarAdministrador(claveInicial string) error {
	if claveInicial == "" {
		return nil
	}
	hay, err := s.usuarios.HayAdministradorConClave()
	if err != nil || hay {
		return err
	}
	if err := domain.ValidarClave(claveInicial); err != nil {
		return err
	}
	admin, err := s.usuarios.BuscarUsuario(IdAdministradorInicial)
	if err != nil {
		return err
	}
	admin.Rol, admin.Activo = domain.RolAdministrador, true
	if err := s.usuarios.ModificarUsuario(*admin); err != nil {
		return err
	}
	hash, err := cifrarClave(claveInicial)
	if err != nil {
		return err
	}
	return s.usuarios.CambiarClave(IdAdministradorInicial, hash)
}
