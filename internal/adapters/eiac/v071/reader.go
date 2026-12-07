package v071

import (
	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac/v06"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// NewReader crea un lector EIAC V07.1 de pólizas.
func NewReader() v06.Reader { return v06.NewReaderVersion(ports.EIACVersionV071) }
