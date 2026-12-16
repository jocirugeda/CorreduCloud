# Lector EIAC V06 de pólizas (CC-12)

Convierte un fichero XML EIAC V06 de pólizas en entidades de dominio, sin depender de la base de datos ni del vault de Obsidian.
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
- **Tipo de mensaje:** se toma de los `DetalleProceso` (`ClasePoliza` → POLIZA, `ClaseRecibo` → RECIBO, `ClaseSiniestro` → SINIESTRO, `ClaseLiquidacion` → LIQUIDACION); si declaran varios tipos, **MIXTO** (ver abajo). Si no hay detalle, se deduce del `CodigoProceso`: 1xx pólizas; 2xx, 72x, 76x y 77x recibos; 3xx y 8xx siniestros; 5xx liquidaciones.
- También devuelve los códigos DGS del emisor y del receptor, y la fecha de creación.
- Codificación: además de UTF-8, admite ISO-8859-1 y Windows-1252.

### Ficheros MIXTO (`SplitPorTipo`)

Ningún lector procesa un fichero MIXTO directamente (PENDIENTES 2.4). `eiac.SplitPorTipo` lo desglosa en un fichero por tipo de objeto (`Poliza`, `Recibo`, `Siniestro`, `Liquidacion`/`CuentaEfectivo`):

- cada fichero lleva la cabecera original con solo los `DetalleProceso` de su tipo, así que `DetectHeader` le asigna ese tipo; si la cabecera no declara ninguno, se copia el del primer objeto, para que siga siendo válido contra el XSD;
- la salida va en UTF-8 y conserva comentarios, atributos y sangrado del original (salvo el espacio entre objetos);
- es streaming: solo retiene la cabecera y el primer objeto de cada tipo.

`IngestFile` (PENDIENTES 3.2) registrará el fichero MIXTO y cada fichero resultante, y procesará estos con su lector.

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
| `Poliza.Certificado` | `DatosPoliza/IdAplicacion` (certificado de una colectiva; vacío en las individuales) |
| `Poliza.Estado` | `SituacionPoliza` (tabla abajo) |
| `Poliza.FechaEfecto` | `Fechas/FechaEfectoActual`: efecto del periodo en curso, no `FechaEfectoInicial` (confirmado, PENDIENTES 1.7) |
| `Poliza.FechaEfectoInicial` | `Fechas/FechaEfectoInicial`: primer efecto del contrato. Si falta, es ilegible o es posterior a `FechaEfectoActual`, AVISO y se usa `FechaEfectoActual` |
| `Poliza.FechaPrimerVencimiento` | `Fechas/FechaPrimerVencimiento` (opcional: ajuste del primer periodo). Si no es posterior al efecto inicial, AVISO y se ignora |
| `Poliza.NuevaProduccion()` | Calculado: `FechaEfectoActual` anterior a la primera renovación (`FechaPrimerVencimiento`, o un año después de `FechaEfectoInicial`). Es la definición del XSD para `ClasePoliza = NP` ("primer año de vida, hasta la primera renovación"), pero no depende de la clase que envíe la compañía: un suplemento o una anulación en el primer año siguen siendo nueva producción. La clase recibida queda en `movimiento_poliza.tipo` |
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

Los contactos del **tomador** marcan como `Principal` el primero de cada tipo (PENDIENTES 2.6); los de los demás roles no se marcan.

### Documento identificativo

| `TipoIdentificacion` | Tratamiento |
|---|---|
| `NI`, `CI`, `EX` | `NormalizeTaxID`: limpia el valor (mayúsculas, sin espacios, guiones, puntos ni barras), detecta NIF / NIE / CIF por el formato y valida la letra o dígito de control |
| `PS` | Pasaporte (`PAS`): solo limpieza y comprobación de que es alfanumérico |
| `OT` | Otro (`OTR`): igual que el pasaporte |
| `NO` | Sin documento: no se puede unificar el cliente |

`NI` se trata igual que `CI`: muchas aseguradoras (y el ejemplo oficial) envían un CIF de persona jurídica con `NI`, así que el tipo real se deduce del propio documento.

### Tablas de códigos (`v06/codigos.go`)

El XSD solo enumera los valores (`xs:restriction`) sin `xs:annotation`; el significado está en las tablas maestras del diccionario de datos EIAC (TIREA / CIMA). Los de `SituacionPoliza`, `FraccionPago` y `TipoIdentificacion` están confirmados (PENDIENTES 1.3).

**`SituacionPoliza`**: estado administrativo del contrato en la cartera de la aseguradora.

| Clave | Significado EIAC | Descripción | Estado |
|---|---|---|---|
| EV | En vigor | Póliza activa, emitida y con cobertura vigente | VIGENTE |
| AN | Anulada | Cancelada definitivamente (impago, rescisión a vencimiento, reemplazo o solicitud del tomador) | ANULADA |
| ES | En suspenso | Temporalmente sin cobertura (p. ej. periodo de gracia vencido antes de la anulación, o paralización acordada) | SUSPENDIDA |
| EX | Expirada / vencida / extinguida | Póliza de duración determinada que llegó a su fecha fin sin renovación tácita | VENCIDA |
| PR | Propuesta (proyecto, presupuesto, retenida); en algunas entidades, *prorrogada* | Ver regla abajo | *se omite* o VIGENTE |

> **Regla para `PR`** (PENDIENTES 1.4). En EIAC significa *Propuesta* (solicitud pendiente de aceptación técnica, firma o cobro del primer recibo), pero algunas versiones o aseguradoras lo usan para *Prorrogada* (contrato vigente). El lector decide por cuándo lo envía la entidad, comparando `Fechas/FechaSituacion` con `Fechas/FechaEfectoActual`:
>
> | Caso | Interpretación | Resultado |
> |---|---|---|
> | Situación anterior al efecto | Propuesta | Se omite con AVISO `POLIZA_EN_PROPUESTA` |
> | Situación igual o posterior al efecto | Prorrogada | Estado VIGENTE con AVISO `POLIZA_PR_PRORROGADA`, para revisarla |
> | Falta alguna de las dos fechas o es ilegible | Propuesta (significado EIAC) | Se omite con AVISO `POLIZA_EN_PROPUESTA` |
>
> Es el único código que cambia el devengo de comisiones: si una compañía usa `PR` de forma distinta, revisar los avisos de sus ficheros.

**`FraccionPago`**: cadencia de facturación de la prima dentro de la anualidad.

| Clave | Significado EIAC | Recibos al año | Forma de pago |
|---|---|---|---|
| AN | Anual | 1 | ANUAL |
| SE | Semestral | 2 | SEMESTRAL |
| CU | Cuatrimestral | 3 | CUATRIMESTRAL |
| TR | Trimestral | 4 | TRIMESTRAL |
| BI | Bimestral | 6 | BIMESTRAL |
| ME | Mensual | 12 | MENSUAL |
| UN | Única | pago único para toda la duración (Vida / Decesos a prima única, temporales) | UNICA |
| EX | Extraordinaria (irregular, excepcional) | fuera del calendario: suplementos, regularizaciones, extornos o fraccionamientos a medida | IRREGULAR |

**`TipoIdentificacion`**: tipo de documento del interviniente (tratamiento en [Documento identificativo](#documento-identificativo)).

| Clave | Significado EIAC | Uso |
|---|---|---|
| NI | NIF / DNI | Personas físicas españolas: 8 dígitos + letra, o NIF K, L, M |
| CI | CIF | Personas jurídicas y entidades (letras A–H, J, N, P–S, U, V, W) |
| EX | NIE / extranjero | Extranjero residente: X, Y, Z + 7 dígitos + letra |
| PS | Pasaporte | No residentes sin NIE |
| OT | Otros | Otros documentos válidos (p. ej. identificadores fiscales extranjeros) |
| NO | No consta | Sin documento: menores asegurados, beneficiarios genéricos, datos históricos migrados |

> **NI frente a CI.** Muchas aseguradoras envían CIF con `NI` (unificación tributaria de la AEAT; el ejemplo oficial lo hace). Por eso `NI`, `CI` y `EX` no se fían de la clave: `NormalizeTaxID` deduce NIF / NIE / CIF por la letra inicial y valida el control.

**`ClasePoliza`**: tipo de movimiento.

| Clave | Movimiento |
|---|---|
| NP | NUEVA_PRODUCCION |
| CA | CARTERA |
| SU | SUPLEMENTO |
| AN | ANULACION |
| PC | CARTERA (pre-cartera de colectivas; confirmado, PENDIENTES 1.6) |

## Incidencias

Cada incidencia lleva severidad, código, mensaje y el XPath del nodo, p. ej.
`/ProcesosEIAC/Objetos/Poliza[2]/DatosRiesgos/Riesgo[1]/RiesgoAutos/Conductores/Conductor[1]/DatosConductor/IdPersona`.

Un **ERROR** descarta el registro (`Poliza == nil`); un **AVISO** no.

| Código | Severidad | Cuándo |
|---|---|---|
| `DOCUMENTO_INVALIDO` | ERROR en el tomador, AVISO en el resto (confirmado, PENDIENTES 2.3) | Formato o dígito de control incorrecto |
| `PERSONA_SIN_IDENTIFICAR` | ERROR en el tomador, AVISO en el resto | `TipoIdentificacion = NO` |
| `TIPO_IDENTIFICACION_DESCONOCIDO` | ERROR en el tomador, AVISO en el resto | Clave no prevista |
| `PERSONA_VACIA` | ERROR en el tomador, AVISO en el resto | Sin `PersonaFisica` ni `PersonaJuridica` |
| `SITUACION_DESCONOCIDA` | ERROR | `SituacionPoliza` no prevista |
| `CLASE_POLIZA_DESCONOCIDA` | ERROR | `ClasePoliza` no prevista |
| `FECHA_INVALIDA` | ERROR (efecto, vencimiento) / AVISO (nacimiento, anulación, situación, efecto inicial, primer vencimiento) | Fecha ilegible |
| `EFECTO_INICIAL_INCOHERENTE` | AVISO | Sin `FechaEfectoInicial` o posterior a `FechaEfectoActual`: se usa `FechaEfectoActual` |
| `PRIMER_VENCIMIENTO_INCOHERENTE` | AVISO | `FechaPrimerVencimiento` no posterior a `FechaEfectoInicial`: se ignora |
| `POLIZA_INVALIDA` | ERROR | Falla `domain.Poliza.Validate` (sin número, vencimiento anterior al efecto…) |
| `POLIZA_EN_PROPUESTA` | AVISO | `SituacionPoliza = PR` anterior a la fecha de efecto (o sin fechas): la póliza se omite |
| `POLIZA_PR_PRORROGADA` | AVISO | `SituacionPoliza = PR` en o tras la fecha de efecto: se carga como VIGENTE |
| `IMPORTE_INVALIDO` | AVISO | `PrimaTotal` ilegible: la prima queda vacía |
| `FRACCION_PAGO_DESCONOCIDA` | AVISO | `FraccionPago` no prevista: forma de pago vacía |
| `OBJETO_NO_SOPORTADO` | AVISO | Objeto distinto de `<Poliza>` |

## Dominio

- **`NormalizeTaxID`:** NIF (8 dígitos + letra, módulo 23), NIF K/L/M, NIE X/Y/Z y CIF (con las reglas de control: letra obligatoria en N, P, Q, R, S y W; dígito obligatorio en A, B, E y H; cualquiera en el resto). Devuelve `ErrDocumentoInvalido` envuelto.
- **`Importe`:** céntimos en `int64`, sin errores de redondeo. Acepta como mucho dos decimales y el rango de `NUMERIC(12,2)`. En JSON se serializa como `"1000.00"`.
- **`NombreMuyDistinto`:** compara nombre y apellidos sin tildes, signos ni partículas; son el mismo si coincide más de la mitad de las palabras del más corto, con tolerancia a erratas. Si no, el servicio de ingesta registra `NOMBRE_DISCREPANTE` y conserva el nombre guardado (PENDIENTES 2.7).
- **`MarcarPrincipales`:** marca como principal el primer contacto de cada tipo.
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
| `TestSplitPorTipo*` (paquete `eiac`) | Fichero MIXTO en UTF-8 e ISO-8859-1: un fichero por tipo, cabecera filtrada, pólizas idénticas al original; cabecera sin detalle del tipo; truncado y objeto desconocido |
| `TestReadMemoria50MB` | 50 MB con menos de 100 MB de heap (se omite con `-short`) |
| `FuzzEIACDecoder` | Ninguna entrada provoca pánico: `go test -run '^$' -fuzz FuzzEIACDecoder ./internal/adapters/eiac/v06` |

Los ficheros sintéticos validan contra el XSD oficial:

```bash
xmllint --noout --schema xsd/v06/ProcesosEIAC_V06.xsd testdata/eiac/v06/*.xml
```

Cobertura: `domain` 100 %, `adapters/eiac` 100 %, `adapters/eiac/v06` 98 %.

## Recibos V06 y V07.1

`v06.NewLectorRecibos()` lee los ficheros de tipo RECIBO (objeto `<Recibo>`, `tipo_recibo`); `v071.NewLectorRecibos()` es el mismo lector para V07.1, cuyo `<Recibo>` solo añade campos opcionales que no se usan (`IdReciboUnico`, `Modificable`, `FechaLimiteRechazo`). Decisiones de PENDIENTES 1.8.

| Campo del dominio | Origen EIAC |
|---|---|
| Póliza | `DatosPoliza`: `CodigoEntidad` (DGS), `IdPoliza`, `IdAplicacion` (certificado). Debe estar ya cargada. |
| `NumeroRecibo` | `DatosRecibo/IdRecibo` |
| `Estado` | `SituacionRecibo` (tabla siguiente) |
| `Tipo` | `ClaseRecibo` (tabla siguiente) |
| `FechaEfecto` / `FechaVencimiento` | `Fechas/FechaEfectoActual` (obligatoria) / `Fechas/FechaVencimiento` |
| `PrimaTotal` / `PrimaNeta` | `DatosImportes/Importes`. La prima total es obligatoria; los extornos llegan en negativo. |
| `Impuestos` | Cargos sobre la prima neta: prima total − prima neta (sin prima neta, vacío) |
| `Comision` | Suma de `DatosComisiones/Comision`: la bruta de cada una o, si no viene, la líquida |
| `Liquidado` / `FechaLiquidacion` | `SituacionRecibo = LI` / su `Fechas/FechaSituacion` |
| `Retenido` | `SituacionRecibo = RE` |

| `SituacionRecibo` | Estado | Además |
|---|---|---|
| `PE` | PENDIENTE | |
| `CO` | COBRADO | |
| `DE` | DEVUELTO | |
| `AN` | ANULADO | |
| `LI` *liquidado* | COBRADO | `liquidado_cia` y `fecha_liquidacion`. Para el cliente el recibo está cobrado; la liquidación con la compañía (neto de prima y comisión) no se deshace aunque luego llegue otra situación. |
| `RE` *retenido / en incidencia* | PENDIENTE | `retenido_cia`. Si el recibo ya estaba DEVUELTO se conserva DEVUELTO (`domain.Recibo.EstadoAlGuardar`), para no ocultar el impago mientras se resuelve la incidencia. `retenido_cia` refleja la última situación recibida. |

| `ClaseRecibo` | Tipo | `ClaseRecibo` | Tipo |
|---|---|---|---|
| `NP` | NUEVA_PRODUCCION | `EX` | EXTORNO |
| `CA` | CARTERA | `PA` | PAGO_ANTICIPADO (decenal y transportes) |
| `PC` | PRE_CARTERA | `PB` | PARTICIPACION_BENEFICIOS |
| `SU` | SUPLEMENTO | `AE` | APORTACION_EXTRAORDINARIA |
| `MO` | MOVIMIENTOS | `AP` | APORTACION_PERIODICA |
| | | `TR` | TRASPASO |

Incidencias propias: `SITUACION_RECIBO_DESCONOCIDA` y `CLASE_RECIBO_DESCONOCIDA` (ERROR), `RECIBO_INVALIDO` (ERROR: falta un dato obligatorio, vencimiento anterior al efecto, prima negativa en un recibo que no es extorno), `IMPORTE_INVALIDO` (ERROR en la prima total; AVISO en la neta y las comisiones) y `FECHA_INVALIDA`.

No se usan todavía: la gestión de cobro (forma de pago, IBAN), los movimientos del recibo, los motivos de devolución (`ErrorDevolucion`) ni los recibos relacionados.

**Tests:** `testdata/eiac/v06/recibos.xml` (un recibo por situación, incluidas `LI` y `RE`, un extorno y uno de una póliza que no existe) con su golden `recibos.golden.json`; `testdata/eiac/v071/recibos.xml` es el mismo en formato V07.1 y da el mismo golden. También se leen los ejemplos oficiales de recibos de CIMA de las dos versiones.

## Siniestros V06 y V07.1

`v06.NewLectorSiniestros()` lee los ficheros de tipo SINIESTRO (objeto `<Siniestro>`, `tipo_siniestro`: declaraciones, movimientos y pagos); `v071.NewLectorSiniestros()` es el mismo lector para V07.1, cuyo `<Siniestro>` solo añade campos que no se usan (`IdSiniestroUnico`, `PorExpediente`). Decisión de PENDIENTES 1.9.

| Campo del dominio | Origen EIAC |
|---|---|
| Póliza | `DatosPoliza`: `CodigoEntidad` (DGS), `IdPoliza`, `IdAplicacion`. Debe estar ya cargada. |
| `NumeroSiniestro` | `DatosSiniestro/IdSiniestroEntidad` (el mismo que usan los mensajes V07.1) |
| `Estado` | Situación más reciente de `SituacionesSiniestro` (mayor `FechaSituacion`; a igualdad, la última de la lista), tabla siguiente |
| `FechaOcurrencia` | `FechaOcurrencia` (obligatoria) |
| `FechaApertura` | `FechaDeclaracion` (declaración a la compañía) |
| `FechaCierre` | `FechaSituacion` de la situación vigente si es `CE` o `RC`; vacía si el siniestro está abierto (también al reabrirse) |
| `Descripcion` | `DescripcionSiniestro` |
| `ImporteReserva` | `ImporteReserva` o, si no viene, la suma de la reserva de los `Expedientes` |
| `ImportePagado` | `TotalPagos` o, si no viene, la suma de `PagosSiniestro/PagoSiniestro/ImportePago` o, en su defecto, de `TotalPagos` de los `Expedientes` |

| `SituacionSiniestro` | Estado |
|---|---|
| `AP` *abierto* | ABIERTO |
| `RA` *reabierto* | ABIERTO |
| `CE` *cerrado* | CERRADO |
| `RC` *rechazado* | RECHAZADO |

EIAC no tiene una situación equivalente a EN_TRAMITE: la ingesta no la produce y queda para la gestión manual.

Incidencias propias: `SITUACION_SINIESTRO_DESCONOCIDA` (ERROR: clave desconocida o ninguna situación con fecha legible) y `SINIESTRO_INVALIDO` (ERROR: falta el número o la ocurrencia, o el cierre es anterior a la ocurrencia). Un importe ilegible es un AVISO (`IMPORTE_INVALIDO`) y queda sin informar.

No se usan todavía: asegurado y contrarios implicados, autoridades, acciones, convenios, figuras (peritos, talleres), lugar, riesgos ni el detalle de los pagos y expedientes más allá de sus importes.

**Tests:** `testdata/eiac/v06/siniestros.xml` (abierto, cerrado con pagos, reabierto con las situaciones desordenadas, rechazado y uno de una póliza que no existe) con su golden `siniestros.golden.json`; `testdata/eiac/v071/siniestros.xml` es el mismo en formato V07.1 y da el mismo golden. También se leen los ejemplos oficiales de siniestros de CIMA de las dos versiones.

## Lector V07.1 de pólizas (`internal/adapters/eiac/v071`, CC-15)

EIAC V07.1 (`xsd/v07_1/ProcesosEIAC-V07-1_V06.xsd`, `TiposEIAC-V07-1_V06.xsd`) extiende el esquema V06. En lo que usa el lector de pólizas solo cambian dos nodos, así que `v071.NewReader()` reutiliza el lector V06 configurado para la versión 7.1 (`v06.NewReaderVersion`), y los structs de `v06/xml.go` admiten ambos formatos:

| Nodo | V06 | V07.1 |
|---|---|---|
| `DatosPoliza/CodigoEntidad` | `tipo_codigosid`: `<CodigoInterno>` y `<CodigoDGS>` | `_t_codigoDGSea`: el código DGS como texto (`<CodigoEntidad>C0058</CodigoEntidad>`) |
| Teléfono | `<Número>` | `<Numero>` |

El resto de diferencias entre los dos XSD no afecta a la póliza que se guarda: `IdPolizaUnico` (nuevo, opcional), `ModalidadRamo` pasa a ser un código (`AU-TER`…) pero sigue llegando `DescripcionModalidad`, `PackComercial`, `ClasePolizaColectiva` (principal o certificado; el certificado sigue saliendo de `IdAplicacion`), `DatosImportes` pasa a ser obligatorio, y nuevas claves de clase de vehículo, forma de pago, códigos postales y correos menos restringidos. Las tablas de códigos que usa el mapper (`SituacionPoliza`, `ClasePoliza`, `FraccionPago`, `TipoIdentificacion`, clase de teléfono) son idénticas en ambas versiones.

Novedad de V07.1: el objeto **`<Mensaje>`** (proceso 601, `ClaseMensaje = MS`), que lee `v071.NewLectorMensajes()` como nota de tramitación del siniestro, con sus adjuntos ([ingesta.md](ingesta.md#mensajes-de-siniestro-y-adjuntos-v071)). Golden: `testdata/eiac/v071/mensajes.golden.json` (`go test ./internal/adapters/eiac/v071 -update`).

**Tests** (`v071/reader_test.go`): `testdata/eiac/v071` contiene los ficheros sintéticos de V06 convertidos al formato V07.1 (validan con su XSD) y deben dar exactamente los registros de los golden de V06; además, el código DGS en `datos_origen`, `Supports` en ambos sentidos y los ejemplos oficiales de CIMA si están en `xsd/v07_1`.

