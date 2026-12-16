package v071

import (
	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac/v06"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// NewLectorSiniestros crea el lector EIAC V07.1 de siniestros: el de V06,
// porque el <Siniestro> de V07.1 solo añade campos que no se usan
// (IdSiniestroUnico, PorExpediente) y los cambios de <CodigoEntidad> y del
// teléfono ya los resuelve el lector V06.
func NewLectorSiniestros() v06.LectorSiniestros {
	return v06.NewLectorSiniestrosVersion(ports.EIACVersionV071)
}
