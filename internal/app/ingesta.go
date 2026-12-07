package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/google/uuid"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// MaxBytesPorDefecto es el tamaño máximo de un fichero EIAC si no se
// configura otro (EIAC_MAX_MB).
const MaxBytesPorDefecto = 100 << 20

// ErrNoEIAC indica que el fichero no es EIAC o su cabecera no es legible: no
// se puede registrar (no hay versión) y se rechaza sin tocar la base de datos.
var ErrNoEIAC = errors.New("el fichero no es un EIAC reconocible")

// Ingesta implementa el caso de uso IngestFile: registra un fichero EIAC, lo
// valida contra el XSD, lo lee con el lector de su versión y tipo y guarda
// los registros, las incidencias y los eventos de outbox. Los adjuntos de los
// mensajes de siniestro (V07.1) se buscan junto al XML y se copian al vault.
type Ingesta struct {
	Repo      ports.Repository
	Validador ports.XSDValidator
	Lectores  []ports.EIACReader
	Vault     ports.VaultStore // destino de los adjuntos de los mensajes
	MaxBytes  int64            // 0: MaxBytesPorDefecto
	DirTemp   string           // para los ficheros de un MIXTO; "" = os.TempDir()
	Log       *slog.Logger     // nil: slog.Default()
}

// ResultadoIngesta resume lo ocurrido con un fichero.
type ResultadoIngesta struct {
	FicheroID      uuid.UUID
	Nombre         string
	Duplicado      bool // ya procesado (mismo SHA-256): no se ha tocado nada
	Estado         string
	RegistrosTotal int
	RegistrosOK    int
	Incidencias    []ports.EIACRecordError
	Partes         []ResultadoIngesta // ficheros en que se dividió un MIXTO
	// Adjuntos son los ficheros de la carpeta del XML que se han copiado al
	// vault como adjuntos de sus mensajes (incluidos los de las partes).
	Adjuntos []string
}

// Rechazado indica si el fichero debe ir a la carpeta de rechazados.
func (r ResultadoIngesta) Rechazado() bool {
	return r.Duplicado || r.Estado == ports.FicheroRechazado
}

// IngestFile procesa el fichero de path. Devuelve error solo si no se puede
// registrar (ErrNoEIAC) o ante un fallo de infraestructura
// (ports.ErrInfraestructura): en ese caso el fichero puede reintentarse.
// Los problemas del contenido se reflejan en el estado y las incidencias.
func (in *Ingesta) IngestFile(ctx context.Context, path string) (ResultadoIngesta, error) {
	return in.ingestar(ctx, path, filepath.Dir(path))
}

// ingestar procesa el fichero de path; los adjuntos de sus mensajes se buscan
// en dirAdjuntos (la carpeta del original también para las partes de un MIXTO).
func (in *Ingesta) ingestar(ctx context.Context, path, dirAdjuntos string) (ResultadoIngesta, error) {
	nombre := filepath.Base(path)
	sum, header, size, err := inspeccionar(path)
	if err != nil {
		return ResultadoIngesta{Nombre: nombre}, err
	}

	reg, err := in.Repo.RegistrarFichero(ctx, ports.FicheroEIAC{NombreOriginal: nombre, SHA256: sum, Header: header})
	if err != nil {
		return ResultadoIngesta{Nombre: nombre}, fmt.Errorf("registrar %s: %w", nombre, err)
	}
	res := ResultadoIngesta{FicheroID: reg.ID, Nombre: nombre, Estado: reg.Estado}
	if reg.Duplicado {
		res.Duplicado = true
		in.log().InfoContext(ctx, "fichero EIAC duplicado", "fichero", nombre, "original", reg.ID, "estado", reg.Estado)
		return res, nil
	}

	if maxBytes := in.maxBytes(); size > maxBytes {
		return in.cerrar(ctx, res, ports.ResultadoFichero{
			Estado: ports.FicheroRechazado,
			Incidencias: []ports.EIACRecordError{{
				Severidad: ports.SeveridadError,
				Codigo:    ports.CodFicheroDemasiadoGrande,
				Mensaje:   fmt.Sprintf("el fichero ocupa %d bytes y el máximo es %d", size, maxBytes),
			}},
		})
	}

	errores, err := in.Validador.Validate(ctx, header.Version, path)
	switch {
	case errors.Is(err, ports.ErrXSDNoDisponible):
		return in.cerrar(ctx, res, rechazo(ports.CodXSDNoDisponible, err.Error()))
	case err != nil:
		return res, fmt.Errorf("validar %s: %w", nombre, err)
	case len(errores) > 0:
		return in.cerrar(ctx, res, ports.ResultadoFichero{Estado: ports.FicheroRechazado, Incidencias: errores})
	}
	if err := in.Repo.ActualizarFichero(ctx, reg.ID, ports.ResultadoFichero{Estado: ports.FicheroValidado}); err != nil {
		return res, fmt.Errorf("marcar %s como validado: %w", nombre, err)
	}

	if header.TipoMensaje == ports.EIACMensajeMixto {
		return in.mixto(ctx, res, path, dirAdjuntos)
	}
	return in.procesar(ctx, res, path, header, dirAdjuntos)
}

// procesar lee el fichero con el lector de su versión y tipo y guarda los
// registros en una sola transacción: un XML que resulta ilegible a medio
// camino no deja nada guardado.
func (in *Ingesta) procesar(ctx context.Context, res ResultadoIngesta, path string, h ports.EIACHeader, dirAdjuntos string) (ResultadoIngesta, error) {
	lector := in.lector(h)
	if lector == nil {
		return in.cerrar(ctx, res, rechazo(ports.CodSinLector,
			fmt.Sprintf("no hay lector para EIAC %s de tipo %q", h.Version, h.TipoMensaje)))
	}

	var out ports.ResultadoFichero
	var adjuntos []string
	copiar := func(ctx context.Context, s ports.SiniestroDestino, m ports.EIACMensaje, a ports.EIACAdjunto) (ports.FicheroVault, error) {
		f, origen, err := in.copiarAdjunto(ctx, dirAdjuntos, s, m, a)
		if err == nil {
			adjuntos = append(adjuntos, origen)
		}
		return f, err
	}
	err := in.Repo.GuardarRegistros(ctx, res.FicheroID, "ingesta:"+res.Nombre, func(lote ports.Lote) error {
		f, err := os.Open(path) //nolint:gosec // ruta del buzón, controlada por el ingestor
		if err != nil {
			return fmt.Errorf("%w: abrir %s: %w", ports.ErrInfraestructura, res.Nombre, err)
		}
		defer f.Close() //nolint:errcheck // solo lectura

		out, adjuntos = ports.ResultadoFichero{}, nil
		return lector.Read(ctx, f, func(rec ports.EIACRecord) error {
			out.RegistrosTotal++
			incs := rec.Incidencias
			ok := (rec.Poliza != nil || rec.Recibo != nil || rec.Siniestro != nil || rec.Mensaje != nil) && !rec.HasErrors()
			if ok {
				var guardado []ports.EIACRecordError
				var err error
				switch {
				case rec.Poliza != nil:
					guardado, err = lote.GuardarPoliza(ctx, *rec.Poliza)
				case rec.Recibo != nil:
					guardado, err = lote.GuardarRecibo(ctx, *rec.Recibo)
				case rec.Siniestro != nil:
					guardado, err = lote.GuardarSiniestro(ctx, *rec.Siniestro)
				default:
					guardado, err = lote.GuardarMensaje(ctx, *rec.Mensaje, copiar)
				}
				if err != nil {
					return err // ports.ErrInfraestructura: aborta y revierte el lote
				}
				incs = append(incs, guardado...)
				ok = !hayErrores(guardado)
			}
			for i := range incs {
				if incs[i].XPath == "" {
					incs[i].XPath = rec.XPath
				}
			}
			out.Incidencias = append(out.Incidencias, incs...)
			if ok {
				out.RegistrosOK++
			}
			return nil
		})
	})

	switch {
	case err == nil:
		res.Adjuntos = adjuntos
		out.Estado = ports.FicheroProcesado
		if len(out.Incidencias) > 0 {
			out.Estado = ports.FicheroConAvisos
		}
	case errors.Is(err, ports.ErrInfraestructura), ctx.Err() != nil:
		return res, fmt.Errorf("guardar registros de %s: %w", res.Nombre, err)
	default:
		// El contenido es ilegible: no se ha guardado nada.
		out = rechazo(ports.CodXMLInvalido, err.Error())
	}
	return in.cerrar(ctx, res, out)
}

// mixto divide un fichero con varios tipos de objeto en un fichero por tipo
// (eiac.SplitPorTipo), registra y procesa cada uno, y resume el resultado en
// el original.
func (in *Ingesta) mixto(ctx context.Context, res ResultadoIngesta, path, dirAdjuntos string) (ResultadoIngesta, error) {
	dir, err := os.MkdirTemp(in.DirTemp, "eiac-mixto-")
	if err != nil {
		return res, fmt.Errorf("%w: directorio temporal: %w", ports.ErrInfraestructura, err)
	}
	defer os.RemoveAll(dir) //nolint:errcheck // limpieza de temporales

	partes, err := dividir(path, dir, res.Nombre)
	if err != nil {
		return in.cerrar(ctx, res, rechazo(ports.CodXMLInvalido, err.Error()))
	}

	resumen := ports.ResultadoFichero{}
	rechazadas := 0
	for _, parte := range partes {
		r, err := in.ingestar(ctx, parte, dirAdjuntos)
		if err != nil {
			return res, fmt.Errorf("procesar %s: %w", filepath.Base(parte), err)
		}
		res.Partes = append(res.Partes, r)
		res.Adjuntos = append(res.Adjuntos, r.Adjuntos...)
		resumen.RegistrosTotal += r.RegistrosTotal
		resumen.RegistrosOK += r.RegistrosOK
		if r.Rechazado() {
			rechazadas++
		}
		resumen.Incidencias = append(resumen.Incidencias, ports.EIACRecordError{
			Severidad: severidadParte(r),
			Codigo:    "PARTE_" + r.Estado,
			Mensaje:   fmt.Sprintf("parte %s (fichero %s): %s, %d de %d registros", r.Nombre, r.FicheroID, r.Estado, r.RegistrosOK, r.RegistrosTotal),
		})
	}

	switch {
	case rechazadas == len(partes):
		resumen.Estado = ports.FicheroRechazado
	case rechazadas == 0 && resumen.RegistrosOK == resumen.RegistrosTotal:
		resumen.Estado = ports.FicheroProcesado
	default:
		resumen.Estado = ports.FicheroConAvisos
	}
	// Las incidencias del original solo resumen las partes; si todo fue bien no hay ninguna.
	if resumen.Estado == ports.FicheroProcesado {
		resumen.Incidencias = nil
	}
	return in.cerrar(ctx, res, resumen)
}

func severidadParte(r ResultadoIngesta) string {
	if r.Rechazado() {
		return ports.SeveridadError
	}
	return ports.SeveridadAviso
}

// dividir escribe un fichero por tipo en dir: "<nombre>.<TIPO>.xml".
func dividir(path, dir, nombre string) ([]string, error) {
	f, err := os.Open(path) //nolint:gosec // ruta del buzón
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // solo lectura

	var abiertos []*os.File
	var rutas []string
	defer func() {
		for _, a := range abiertos {
			_ = a.Close() // los cierres con error se detectan abajo
		}
	}()
	_, err = eiac.SplitPorTipo(f, func(tipo string) (io.Writer, error) {
		ruta := filepath.Join(dir, fmt.Sprintf("%s.%s.xml", nombre, tipo))
		out, err := os.Create(ruta) //nolint:gosec // directorio temporal propio
		if err != nil {
			return nil, err
		}
		abiertos = append(abiertos, out)
		rutas = append(rutas, ruta)
		return out, nil
	})
	if err != nil {
		return nil, err
	}
	for _, a := range abiertos {
		if err := a.Close(); err != nil {
			return nil, err
		}
	}
	abiertos = nil
	return rutas, nil
}

// cerrar guarda el estado final del fichero y lo copia en el resultado.
func (in *Ingesta) cerrar(ctx context.Context, res ResultadoIngesta, out ports.ResultadoFichero) (ResultadoIngesta, error) {
	if err := in.Repo.ActualizarFichero(ctx, res.FicheroID, out); err != nil {
		return res, fmt.Errorf("cerrar %s: %w", res.Nombre, err)
	}
	res.Estado = out.Estado
	res.RegistrosTotal = out.RegistrosTotal
	res.RegistrosOK = out.RegistrosOK
	res.Incidencias = out.Incidencias
	in.log().InfoContext(ctx, "fichero EIAC procesado",
		"fichero", res.Nombre, "id", res.FicheroID, "estado", res.Estado,
		"registros", res.RegistrosTotal, "ok", res.RegistrosOK, "incidencias", len(res.Incidencias))
	return res, nil
}

// copiarAdjunto copia al vault el fichero de un adjunto, que debe estar en
// dirAdjuntos con el nombre que indica el mensaje. Devuelve también la ruta
// de origen, para que el buzón lo archive junto al XML.
func (in *Ingesta) copiarAdjunto(ctx context.Context, dirAdjuntos string, s ports.SiniestroDestino,
	m ports.EIACMensaje, a ports.EIACAdjunto) (ports.FicheroVault, string, error) {
	origen := filepath.Join(dirAdjuntos, filepath.Base(a.Nombre))
	info, err := os.Stat(origen)
	switch {
	case errors.Is(err, os.ErrNotExist), err == nil && !info.Mode().IsRegular():
		return ports.FicheroVault{}, "", fmt.Errorf("%w: %s", ports.ErrAdjuntoNoEncontrado, a.Nombre)
	case err != nil:
		return ports.FicheroVault{}, "", fmt.Errorf("%w: adjunto %s: %w", ports.ErrInfraestructura, a.Nombre, err)
	}
	if in.Vault == nil {
		return ports.FicheroVault{}, "", fmt.Errorf("%w: no hay vault configurado para los adjuntos", ports.ErrInfraestructura)
	}
	f, err := in.Vault.CopiarFichero(ctx, origen, RutaAdjunto(s, m, a))
	if err != nil {
		return ports.FicheroVault{}, "", err
	}
	return f, origen, nil
}

// RutaAdjunto es el destino en el vault del adjunto de un mensaje:
//
//	_EIAC/Adjuntos/<DGS>-<siniestro>/<AAAA-MM-DD> <DGS> <IdMensaje> <nombre>
//
// El nombre del fichero es único en todo el vault (IdMensaje es único por
// compañía), así que la nota del siniestro lo puede enlazar con un wikilink
// sin ruta; la fecha lo ordena cronológicamente.
func RutaAdjunto(s ports.SiniestroDestino, m ports.EIACMensaje, a ports.EIACAdjunto) ports.RutaVault {
	return ports.RutaVault{
		Segmentos: []string{
			"_EIAC", "Adjuntos",
			s.CompaniaDGS + "-" + s.Numero,
			fmt.Sprintf("%s %s %s %s", m.Fecha.Format("2006-01-02"), s.CompaniaDGS, m.IDMensaje, a.Nombre),
		},
	}
}

func (in *Ingesta) lector(h ports.EIACHeader) ports.EIACReader {
	for _, l := range in.Lectores {
		if l.Supports(h) {
			return l
		}
	}
	return nil
}

func (in *Ingesta) maxBytes() int64 {
	if in.MaxBytes > 0 {
		return in.MaxBytes
	}
	return MaxBytesPorDefecto
}

func (in *Ingesta) log() *slog.Logger {
	if in.Log != nil {
		return in.Log
	}
	return slog.Default()
}

// inspeccionar calcula el SHA-256 y lee la cabecera del fichero.
func inspeccionar(path string) (sum string, h ports.EIACHeader, size int64, err error) {
	f, err := os.Open(path) //nolint:gosec // ruta del buzón
	if err != nil {
		return "", h, 0, fmt.Errorf("%w: abrir %s: %w", ports.ErrInfraestructura, path, err)
	}
	defer f.Close() //nolint:errcheck // solo lectura

	hash := sha256.New()
	size, err = io.Copy(hash, f)
	if err != nil {
		return "", h, 0, fmt.Errorf("%w: leer %s: %w", ports.ErrInfraestructura, path, err)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", h, 0, fmt.Errorf("%w: leer %s: %w", ports.ErrInfraestructura, path, err)
	}
	h, err = eiac.DetectHeader(f)
	if err != nil {
		return "", h, 0, fmt.Errorf("%w: %w", ErrNoEIAC, err)
	}
	return hex.EncodeToString(hash.Sum(nil)), h, size, nil
}

func rechazo(codigo, mensaje string) ports.ResultadoFichero {
	return ports.ResultadoFichero{
		Estado: ports.FicheroRechazado,
		Incidencias: []ports.EIACRecordError{{
			Severidad: ports.SeveridadError, Codigo: codigo, Mensaje: mensaje,
		}},
	}
}

func hayErrores(incs []ports.EIACRecordError) bool {
	for _, i := range incs {
		if i.Severidad == ports.SeveridadError {
			return true
		}
	}
	return false
}
