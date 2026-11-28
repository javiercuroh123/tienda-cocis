package outbound

import (
	"database/sql"
	"errors"
	"tienda-cocis-backend/internal/domain"
	"tienda-cocis-backend/internal/ports"
)

// RepositorioUsuarios guarda las cuentas de acceso (tabla usuarios).
type RepositorioUsuarios struct {
	db *DatabaseConnection
}

func NuevoRepositorioUsuarios(db *DatabaseConnection) ports.UsuarioRepository {
	return &RepositorioUsuarios{db: db}
}

const columnasUsuario = `"idUsuario", "nombre", "correo", "rol", "activo"`

func escanearUsuario(fila interface{ Scan(...any) error }, u *domain.Usuario, extra ...any) error {
	var rol string
	destino := append([]any{&u.IdUsuario, &u.Nombre, &u.Correo, &rol, &u.Activo}, extra...)
	if err := fila.Scan(destino...); err != nil {
		return err
	}
	u.Rol = domain.Rol(rol)
	return nil
}

func (r *RepositorioUsuarios) ListarUsuarios() ([]domain.Usuario, error) {
	filas, err := r.db.ObtenerConexion().Query(`SELECT ` + columnasUsuario + ` FROM usuarios ORDER BY "nombre"`)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	lista := []domain.Usuario{}
	for filas.Next() {
		var u domain.Usuario
		if err := escanearUsuario(filas, &u); err != nil {
			return nil, err
		}
		lista = append(lista, u)
	}
	return lista, filas.Err()
}

func (r *RepositorioUsuarios) BuscarUsuario(idUsuario string) (*domain.Usuario, error) {
	var u domain.Usuario
	fila := r.db.ObtenerConexion().QueryRow(`SELECT `+columnasUsuario+` FROM usuarios WHERE "idUsuario" = $1`, idUsuario)
	if err := escanearUsuario(fila, &u); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.NoEncontrado("usuario no encontrado")
		}
		return nil, err
	}
	return &u, nil
}

func (r *RepositorioUsuarios) BuscarPorCorreo(correo string) (*domain.Usuario, error) {
	var u domain.Usuario
	var hash sql.NullString
	fila := r.db.ObtenerConexion().QueryRow(`SELECT `+columnasUsuario+`, "claveHash" FROM usuarios WHERE "correo" = $1`, correo)
	if err := escanearUsuario(fila, &u, &hash); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.NoEncontrado("usuario no encontrado")
		}
		return nil, err
	}
	u.ClaveHash = hash.String
	return &u, nil
}

func (r *RepositorioUsuarios) GuardarUsuario(u domain.Usuario) error {
	_, err := r.db.ObtenerConexion().Exec(
		`INSERT INTO usuarios ("idUsuario", "nombre", "correo", "rol", "activo", "claveHash") VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''))`,
		u.IdUsuario, u.Nombre, u.Correo, string(u.Rol), u.Activo, u.ClaveHash)
	return traducirError(err)
}

func (r *RepositorioUsuarios) ModificarUsuario(u domain.Usuario) error {
	res, err := r.db.ObtenerConexion().Exec(
		`UPDATE usuarios SET "nombre" = $2, "correo" = $3, "rol" = $4, "activo" = $5 WHERE "idUsuario" = $1`,
		u.IdUsuario, u.Nombre, u.Correo, string(u.Rol), u.Activo)
	return exigirFila(res, err, "usuario no encontrado")
}

func (r *RepositorioUsuarios) CambiarClave(idUsuario, claveHash string) error {
	res, err := r.db.ObtenerConexion().Exec(`UPDATE usuarios SET "claveHash" = $2 WHERE "idUsuario" = $1`, idUsuario, claveHash)
	return exigirFila(res, err, "usuario no encontrado")
}

func (r *RepositorioUsuarios) BorrarUsuario(idUsuario string) error {
	res, err := r.db.ObtenerConexion().Exec(`DELETE FROM usuarios WHERE "idUsuario" = $1`, idUsuario)
	return exigirFila(res, err, "usuario no encontrado")
}

func (r *RepositorioUsuarios) ContarAdministradoresActivos() (int, error) {
	var n int
	err := r.db.ObtenerConexion().QueryRow(
		`SELECT count(*) FROM usuarios WHERE "rol" = 'administrador' AND "activo"`).Scan(&n)
	return n, err
}

func (r *RepositorioUsuarios) HayAdministradorConClave() (bool, error) {
	var hay bool
	err := r.db.ObtenerConexion().QueryRow(
		`SELECT EXISTS (SELECT 1 FROM usuarios WHERE "rol" = 'administrador' AND "activo" AND "claveHash" IS NOT NULL)`).Scan(&hay)
	return hay, err
}
