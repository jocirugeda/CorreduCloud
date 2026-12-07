package v071

import (
	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac/v06"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// NewLectorRecibos crea el lector EIAC V07.1 de recibos: el de V06, porque
// el objeto <Recibo> de V07.1 solo añade campos opcionales que no se usan
// (IdReciboUnico, Modificable, FechaLimiteRechazo) y los cambios de
// <CodigoEntidad> y del teléfono ya los resuelve el lector V06.
func NewLectorRecibos() v06.LectorRecibos {
	return v06.NewLectorRecibosVersion(ports.EIACVersionV071)
}
