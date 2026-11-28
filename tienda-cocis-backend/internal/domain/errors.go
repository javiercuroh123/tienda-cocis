package domain

// TipoError clasifica los errores de negocio para que el adaptador HTTP elija el código.
type TipoError int

const (
	ErrorValidacion TipoError = iota
	ErrorNoEncontrado
	ErrorConflicto
	ErrorNoAutorizado // sin sesión o credenciales incorrectas (401)
	ErrorProhibido    // con sesión pero sin permiso (403)
)

// ErrorNegocio transporta un mensaje legible para la interfaz y su clasificación.
type ErrorNegocio struct {
	Tipo    TipoError
	Mensaje string
}

func (e *ErrorNegocio) Error() string { return e.Mensaje }

func Invalido(mensaje string) error     { return &ErrorNegocio{ErrorValidacion, mensaje} }
func NoEncontrado(mensaje string) error { return &ErrorNegocio{ErrorNoEncontrado, mensaje} }
func Conflicto(mensaje string) error    { return &ErrorNegocio{ErrorConflicto, mensaje} }
func NoAutorizado(mensaje string) error { return &ErrorNegocio{ErrorNoAutorizado, mensaje} }
func Prohibido(mensaje string) error    { return &ErrorNegocio{ErrorProhibido, mensaje} }
