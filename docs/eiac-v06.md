# Lector EIAC V06 de pólizas (CC-12)

Convierte un fichero XML EIAC V06 de pólizas en entidades de dominio, sin depender de la base de datos ni de Nextcloud.
Fuentes de la estructura: `xsd/v06/ProcesosEIAC_V06.xsd`, `xsd/v06/TiposEIAC_V06.xsd` y los ejemplos oficiales de CIMA (no se redistribuyen en el repositorio).

## Paquetes

| Paquete | Responsabilidad |
|---|---|
| `internal/domain` | `Poliza`, `Cliente`, `Interviniente`, `MovimientoPoliza`, `Contacto`; `NormalizeTaxID` / `NormalizeOtherID`; `Importe` |
| `internal/ports` (`eiac.go`) | Interfaz `EIACReader` y tipos `EIACHeader`, `EIACRecord`, `EIACPoliza`, `EIACRecordError` |
| `internal/adapters/eiac` | Común a V06 y V07.1: `NewDecoder`, `DetectHeader`, `ReadHeader`, `NextStart`, `ParseFecha`, `XPath` |
| `internal/adapters/eiac/v06` | `Reader` (streaming), structs XML, tablas de códigos y mapper |

Las dependencias siguen la regla hexagonal: `domain` no importa nada del proyecto, `ports` solo importa `domain` y los adaptadores dependen de `ports`.

## Uso

```go
f, _ := os.Open(path)
h, err := eiac.DetectHeader(f) // lee solo <Cabecera>
// … elegir lector con reader.Supports(h) y rebobinar el fichero …
f.Seek(0, io.SeekStart)

err = v06.NewReader().Read(ctx, f, func(rec ports.EIACRecord) error {
    for _, inc := range rec.Incidencias { /* guardar en incidencia_ingesta */ }
    if rec.Poliza == nil {
        return nil // descartado (ERROR) u omitido (p. ej. póliza en propuesta)
    }
    // persistir rec.Poliza.Poliza, rec.Poliza.Intervinientes y rec.Poliza.Movimiento
    return nil
})
```

## Cabecera (`DetectHeader`)

- Exige la raíz `{http://www.tirea.es/EIAC/ProcesosEIAC}ProcesosEIAC` seguida de `<Cabecera>`.
- **Versión:** `<Version>6.0</Version>` → `V06`; `7.1` → `V07.1`; cualquier otra → `ErrVersionNoSoportada`.
- **Tipo de mensaje:** se toma del primer `DetalleProceso` (`ClasePoliza` → POLIZA, `ClaseRecibo` → RECIBO, `ClaseSiniestro` → SINIESTRO, `ClaseLiquidacion` → LIQUIDACION). Si no hay detalle, se deduce del `CodigoProceso`: 1xx pólizas; 2xx, 72x, 76x y 77x recibos; 3xx y 8xx siniestros; 5xx liquidaciones.
- También devuelve los códigos DGS del emisor y del receptor, y la fecha de creación.
- Codificación: además de UTF-8, admite ISO-8859-1 y Windows-1252.

## Lectura en streaming

`Reader.Read` recorre `<Objetos>` con `xml.Decoder.Token()` y decodifica cada `<Poliza>` por separado con `DecodeElement`. La memoria no crece con el tamaño del fichero: con 50 MB (17 098 pólizas) el pico de heap fue de 3,9 MB.

| Situación | Comportamiento |
|---|---|
| Objeto `<Poliza>` | Se mapea y se emite un `EIACRecord` |
| Otro objeto (`<Recibo>`, `<Siniestro>`…) | Se salta y se emite con un AVISO `OBJETO_NO_SOPORTADO` |
| Incidencias de datos | Se acumulan en el registro; **no** abortan el fichero |
| XML mal formado o truncado, cabecera no soportada, `ctx` cancelado o error de `emit` | Abortan la lectura con un error envuelto con contexto |

`encoding/xml` no resuelve entidades externas, así que no hay riesgo de XXE.

## Mapeo a dominio

| Dominio | Origen EIAC V06 |
|---|---|
| `Poliza.CompaniaDGS` | `DatosPoliza/CodigoEntidad/CodigoDGS` |
| `Poliza.RamoCodigo` | `DatosPoliza/DatosRamo/RamoDGS` |
| `Poliza.NumeroPoliza` | `DatosPoliza/IdPoliza` |
| `Poliza.Estado` | `SituacionPoliza` (tabla abajo) |
| `Poliza.FechaEfecto` | `Fechas/FechaEfectoActual` |
| `Poliza.FechaVencimiento` | `Fechas/FechaVencimiento`; `9999-12-31` (vitalicia) → sin vencimiento |
| `Poliza.FormaPago` | `FraccionPago` (tabla abajo) |
| `Poliza.PrimaTotal` | `DatosImportes/Importes/PrimaTotal` |
| `Poliza.Producto` | `DatosRamo/DescripcionModalidad`, o `DescripcionRamo` si no hay modalidad |
| `Poliza.DescripcionRiesgo` | `DatosRiesgos/Riesgo/DescripcionRiesgo`, sin repetir, unidos con `; ` |
| `MovimientoPoliza.Tipo` | `ClasePoliza` (tabla abajo) |
| `MovimientoPoliza.Fecha` | Fecha de efecto; en anulaciones, `DatosAnulacion/FechaAnulacion` o, si falta, `Fechas/FechaSituacion` |
| `MovimientoPoliza.DatosOrigen` | JSON de los nodos decodificados (para `movimiento_poliza.datos_origen`) |

### Intervinientes

| Rol | Origen |
|---|---|
| TOMADOR | `Tomador` (obligatorio) |
| ASEGURADO | `Asegurado`; `Riesgo/RiesgoVida/Persona`, `RiesgoSalud/Persona`, `RiesgoAccidentes/Persona` |
| CONDUCTOR | `Riesgo/RiesgoAutos/Conductores/Conductor/DatosConductor` |
| BENEFICIARIO | `Riesgo/Beneficiarios/Beneficiario/Persona` (los beneficiarios sin persona, p. ej. "herederos legales", se ignoran) |

Un mismo cliente con el mismo rol aparece una sola vez. Cada cliente incluye sus contactos:

- dirección postal compuesta desde `Domicilio`;
- teléfonos: `Clase = MV` se guarda como `MOVIL` y el resto como `TEL`;
- emails, en minúsculas.

### Documento identificativo

| `TipoIdentificacion` | Tratamiento |
|---|---|
| `NI`, `CI`, `EX` | `NormalizeTaxID`: limpia el valor (mayúsculas, sin espacios, guiones, puntos ni barras), detecta NIF / NIE / CIF por el formato y valida la letra o dígito de control |
| `PS` | Pasaporte (`PAS`): solo limpieza y comprobación de que es alfanumérico |
| `OT` | Otro (`OTR`): igual que el pasaporte |
| `NO` | Sin documento: no se puede unificar el cliente |

`NI` se trata igual que `CI` porque el ejemplo oficial envía un CIF de persona jurídica con `NI`.

### Tablas de códigos (`v06/codigos.go`)

| `SituacionPoliza` | Estado | | `FraccionPago` | Forma de pago | | `ClasePoliza` | Movimiento |
|---|---|---|---|---|---|---|---|
| EV | VIGENTE | | AN | ANUAL | | NP | NUEVA_PRODUCCION |
| AN | ANULADA | | SE | SEMESTRAL | | CA | CARTERA |
| ES | SUSPENDIDA | | CU | CUATRIMESTRAL | | SU | SUPLEMENTO |
| EX | VENCIDA | | TR | TRIMESTRAL | | AN | ANULACION |
| PR | *se omite (propuesta)* | | BI | BIMESTRAL | | PC | CARTERA |
| | | | ME | MENSUAL | | | |
| | | | UN | UNICA | | | |
| | | | EX | *sin informar* | | | |

El XSD solo enumera los valores; los significados se han interpretado por las siglas (ver [PENDIENTES.md](PENDIENTES.md)).

## Incidencias

Cada incidencia lleva severidad, código, mensaje y el XPath del nodo, p. ej.
`/ProcesosEIAC/Objetos/Poliza[2]/DatosRiesgos/Riesgo[1]/RiesgoAutos/Conductores/Conductor[1]/DatosConductor/IdPersona`.

Un **ERROR** descarta el registro (`Poliza == nil`); un **AVISO** no.

| Código | Severidad | Cuándo |
|---|---|---|
| `DOCUMENTO_INVALIDO` | ERROR en el tomador, AVISO en el resto | Formato o dígito de control incorrecto |
| `PERSONA_SIN_IDENTIFICAR` | ERROR en el tomador, AVISO en el resto | `TipoIdentificacion = NO` |
| `TIPO_IDENTIFICACION_DESCONOCIDO` | ERROR en el tomador, AVISO en el resto | Clave no prevista |
| `PERSONA_VACIA` | ERROR en el tomador, AVISO en el resto | Sin `PersonaFisica` ni `PersonaJuridica` |
| `SITUACION_DESCONOCIDA` | ERROR | `SituacionPoliza` no prevista |
| `CLASE_POLIZA_DESCONOCIDA` | ERROR | `ClasePoliza` no prevista |
| `FECHA_INVALIDA` | ERROR (efecto, vencimiento) / AVISO (nacimiento, anulación, situación) | Fecha ilegible |
| `POLIZA_INVALIDA` | ERROR | Falla `domain.Poliza.Validate` (sin número, vencimiento anterior al efecto…) |
| `POLIZA_EN_PROPUESTA` | AVISO | `SituacionPoliza = PR`: la póliza se omite |
| `IMPORTE_INVALIDO` | AVISO | `PrimaTotal` ilegible: la prima queda vacía |
| `FRACCION_PAGO_DESCONOCIDA` | AVISO | `FraccionPago` sin equivalente: forma de pago vacía |
| `OBJETO_NO_SOPORTADO` | AVISO | Objeto distinto de `<Poliza>` |

## Dominio

- **`NormalizeTaxID`:** NIF (8 dígitos + letra, módulo 23), NIF K/L/M, NIE X/Y/Z y CIF (con las reglas de control: letra obligatoria en N, P, Q, R, S y W; dígito obligatorio en A, B, E y H; cualquiera en el resto). Devuelve `ErrDocumentoInvalido` envuelto.
- **`Importe`:** céntimos en `int64`, sin errores de redondeo. Acepta como mucho dos decimales y el rango de `NUMERIC(12,2)`. En JSON se serializa como `"1000.00"`.
- **`Poliza.Validate`:** compañía, ramo, número, fecha de efecto y estado obligatorios; vencimiento no anterior al efecto.

## Tests

| Test | Qué cubre |
|---|---|
| `TestReadGolden` | 4 ficheros sintéticos de `testdata/eiac/v06` (autos, hogar, vida, incidencias) frente a sus `.golden.json`. Regenerar con `go test ./internal/adapters/eiac/v06 -update` |
| `TestReadIncidencias` | NIF inválido del tomador → ERROR y el resto continúa; avisos de conductor y asegurado; póliza en propuesta |
| `TestReadDatosOrigen` | `DatosOrigen` es JSON válido |
| `TestReadObjetoNoSoportado` | `<Recibo>` se salta y los índices y XPath siguen siendo correctos |
| `TestReadErrores` | No EIAC, otra versión, otro mensaje, sin `<Objetos>`, truncado, mal formado, error de `emit`, contexto cancelado |
| `TestMapperCasos` | Ramas del mapper que no aparecen en los ficheros |
| `TestEjemplosOficiales` | Procesa los ejemplos de CIMA si están en `xsd/v06` (se omite si no) |
| `TestReadMemoria50MB` | 50 MB con menos de 100 MB de heap (se omite con `-short`) |
| `FuzzEIACDecoder` | Ninguna entrada provoca pánico: `go test -run '^$' -fuzz FuzzEIACDecoder ./internal/adapters/eiac/v06` |

Los ficheros sintéticos validan contra el XSD oficial:

```bash
xmllint --noout --schema xsd/v06/ProcesosEIAC_V06.xsd testdata/eiac/v06/*.xml
```

Cobertura: `domain` 100 %, `adapters/eiac` 100 %, `adapters/eiac/v06` 98 %.
