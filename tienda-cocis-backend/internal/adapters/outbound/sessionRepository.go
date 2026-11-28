package outbound

import (
	"database/sql"
	"errors"
	"tienda-cocis-backend/internal/domain"
	"tienda-cocis-backend/internal/ports"
	"time"
)

// RepositorioSesiones guarda las sesiones abiertas. Solo conoce el hash del código.
type RepositorioSesiones struct {
	db *DatabaseConnection
}

func NuevoRepositorioSesiones(db *DatabaseConnection) ports.SesionRepository {
	return &RepositorioSesiones{db: db}
}

func (r *RepositorioSesiones) CrearSesion(idSesion, idUsuario string, creada, expira time.Time) error {
	_, err := r.db.ObtenerConexion().Exec(
		`INSERT INTO sesiones ("idSesion", "idUsuario", "creada", "expira") VALUES ($1, $2, $3, $4)`,
		idSesion, idUsuario, creada.UTC(), expira.UTC())
	return traducirError(err)
}

func (r *RepositorioSesiones) UsuarioDeSesion(idSesion string, ahora time.Time) (*domain.Usuario, error) {
	var u domain.Usuario
	fila := r.db.ObtenerConexion().QueryRow(
		`SELECT u."idUsuario", u."nombre", u."correo", u."rol", u."activo"
		   FROM sesiones s JOIN usuarios u ON u."idUsuario" = s."idUsuario"
		  WHERE s."idSesion" = $1 AND s."expira" > $2 AND u."activo"`, idSesion, ahora.UTC())
	if err := escanearUsuario(fila, &u); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.NoAutorizado("inicia sesión para continuar")
		}
		return nil, err
	}
	return &u, nil
}

func (r *RepositorioSesiones) BorrarSesion(idSesion string) error {
	_, err := r.db.ObtenerConexion().Exec(`DELETE FROM sesiones WHERE "idSesion" = $1`, idSesion)
	return err
}

func (r *RepositorioSesiones) BorrarSesionesDe(idUsuario string) error {
	_, err := r.db.ObtenerConexion().Exec(`DELETE FROM sesiones WHERE "idUsuario" = $1`, idUsuario)
	return err
}

func (r *RepositorioSesiones) BorrarVencidas(ahora time.Time) error {
	_, err := r.db.ObtenerConexion().Exec(`DELETE FROM sesiones WHERE "expira" <= $1`, ahora.UTC())
	return err
}
