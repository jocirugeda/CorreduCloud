package v06

// Structs del objeto <Poliza> de EIAC V06 (TiposEIAC_V06.xsd, tipo_poliza).
// Solo se decodifican los nodos que usa el dominio: el resto se ignora.
// Las etiquetas JSON dan forma al fragmento que se guarda en
// movimiento_poliza.datos_origen para auditoría.

type xmlPoliza struct {
	DatosPoliza     xmlDatosPoliza `xml:"DatosPoliza" json:"datosPoliza"`
	SituacionPoliza string         `xml:"SituacionPoliza" json:"situacionPoliza"`
	ClasePoliza     string         `xml:"ClasePoliza" json:"clasePoliza"`
	DatosAnulacion  *xmlAnulacion  `xml:"DatosAnulacion" json:"datosAnulacion,omitempty"`
	Fechas          xmlFechas      `xml:"Fechas" json:"fechas"`
	DuracionPoliza  string         `xml:"DuracionPoliza" json:"duracionPoliza"`
	Riesgos         []xmlRiesgo    `xml:"DatosRiesgos>Riesgo" json:"riesgos"`
	Importes        *xmlImportes   `xml:"DatosImportes>Importes" json:"importes,omitempty"`
	FraccionPago    string         `xml:"FraccionPago" json:"fraccionPago"`
	Tomador         xmlPersona     `xml:"Tomador" json:"tomador"`
	Asegurado       *xmlPersona    `xml:"Asegurado" json:"asegurado,omitempty"`
}

type xmlCodigos struct {
	CodigoInterno string `xml:"CodigoInterno" json:"codigoInterno"`
	CodigoDGS     string `xml:"CodigoDGS" json:"codigoDGS"`
}

type xmlDatosPoliza struct {
	IdPoliza         string     `xml:"IdPoliza" json:"idPoliza"`
	IdAplicacion     string     `xml:"IdAplicacion" json:"idAplicacion,omitempty"`
	NumeroSuplemento string     `xml:"NumeroSuplemento" json:"numeroSuplemento,omitempty"`
	CodigoEntidad    xmlCodigos `xml:"CodigoEntidad" json:"codigoEntidad"`
	DatosRamo        xmlRamo    `xml:"DatosRamo" json:"datosRamo"`
}

type xmlRamo struct {
	RamoDGS              string `xml:"RamoDGS" json:"ramoDGS"`
	RamoEntidad          string `xml:"RamoEntidad" json:"ramoEntidad"`
	DescripcionRamo      string `xml:"DescripcionRamo" json:"descripcionRamo"`
	ModalidadRamo        string `xml:"ModalidadRamo" json:"modalidadRamo,omitempty"`
	DescripcionModalidad string `xml:"DescripcionModalidad" json:"descripcionModalidad,omitempty"`
}

type xmlAnulacion struct {
	FechaAnulacion  string `xml:"FechaAnulacion" json:"fechaAnulacion"`
	MotivoAnulacion string `xml:"MotivoAnulacion" json:"motivoAnulacion"`
}

type xmlFechas struct {
	FechaSituacion     string `xml:"FechaSituacion" json:"fechaSituacion"`
	FechaEfectoInicial string `xml:"FechaEfectoInicial" json:"fechaEfectoInicial"`
	FechaEfectoActual  string `xml:"FechaEfectoActual" json:"fechaEfectoActual"`
	FechaVencimiento   string `xml:"FechaVencimiento" json:"fechaVencimiento"`
	FechaEmision       string `xml:"FechaEmision" json:"fechaEmision"`
}

type xmlImportes struct {
	PrimaTotal string `xml:"PrimaTotal" json:"primaTotal"`
	PrimaNeta  string `xml:"PrimaNeta" json:"primaNeta,omitempty"`
}

// xmlRiesgo recoge, de entre los riesgos por ramo (choice en el XSD), solo
// los que identifican personas: asegurados de vida, salud y accidentes,
// conductores de autos y beneficiarios.
type xmlRiesgo struct {
	DescripcionRiesgo string            `xml:"DescripcionRiesgo" json:"descripcionRiesgo"`
	AseguradoVida     *xmlPersonaFisica `xml:"RiesgoVida>Persona" json:"aseguradoVida,omitempty"`
	AseguradoSalud    *xmlPersonaFisica `xml:"RiesgoSalud>Persona" json:"aseguradoSalud,omitempty"`
	AseguradoAccid    *xmlPersonaFisica `xml:"RiesgoAccidentes>Persona" json:"aseguradoAccidentes,omitempty"`
	Conductores       []xmlConductor    `xml:"RiesgoAutos>Conductores>Conductor" json:"conductores,omitempty"`
	Beneficiarios     []xmlBeneficiario `xml:"Beneficiarios>Beneficiario" json:"beneficiarios,omitempty"`
}

type xmlConductor struct {
	DatosConductor xmlPersonaFisica `xml:"DatosConductor" json:"datosConductor"`
	ClaseConductor string           `xml:"ClaseConductor" json:"claseConductor"`
}

type xmlBeneficiario struct {
	Persona     *xmlPersona `xml:"Persona" json:"persona,omitempty"`
	Orden       string      `xml:"Orden" json:"orden"`
	Descripcion string      `xml:"DescripcionBeneficiario" json:"descripcion,omitempty"`
}

// xmlPersona es tipo_persona: choice entre persona física y jurídica.
type xmlPersona struct {
	Fisica   *xmlPersonaFisica   `xml:"PersonaFisica" json:"personaFisica,omitempty"`
	Juridica *xmlPersonaJuridica `xml:"PersonaJuridica" json:"personaJuridica,omitempty"`
}

type xmlPersonaFisica struct {
	TipoIdentificacion string        `xml:"TipoIdentificacion" json:"tipoIdentificacion"`
	IdPersona          string        `xml:"IdPersona" json:"idPersona"`
	Nombre             string        `xml:"Nombre" json:"nombre"`
	Apellido1          string        `xml:"Apellido1" json:"apellido1"`
	Apellido2          string        `xml:"Apellido2" json:"apellido2,omitempty"`
	Domicilio          *xmlDomicilio `xml:"Domicilio" json:"domicilio,omitempty"`
	FechaNacimiento    string        `xml:"FechaNacimiento" json:"fechaNacimiento,omitempty"`
	Contacto           *xmlContacto  `xml:"DatosContacto" json:"contacto,omitempty"`
}

type xmlPersonaJuridica struct {
	TipoIdentificacion string        `xml:"TipoIdentificacion" json:"tipoIdentificacion"`
	IdPersona          string        `xml:"IdPersona" json:"idPersona"`
	RazonSocial        string        `xml:"RazonSocial" json:"razonSocial"`
	Domicilio          *xmlDomicilio `xml:"Domicilio" json:"domicilio,omitempty"`
	Contacto           *xmlContacto  `xml:"DatosContacto" json:"contacto,omitempty"`
}

type xmlDomicilio struct {
	ClaseVia      string `xml:"ClaseVia" json:"claseVia,omitempty"`
	NombreVia     string `xml:"NombreVia" json:"nombreVia"`
	OtrosDatosVia string `xml:"OtrosDatosVia" json:"otrosDatosVia,omitempty"`
	CodigoPostal  string `xml:"CodigoPostal" json:"codigoPostal"`
	Poblacion     string `xml:"Poblacion" json:"poblacion"`
	Provincia     string `xml:"Provincia" json:"provincia"`
	Pais          string `xml:"Pais" json:"pais,omitempty"`
}

type xmlContacto struct {
	Telefonos []xmlTelefono `xml:"Telefonos>Telefono" json:"telefonos,omitempty"`
	Emails    []xmlEmail    `xml:"Emails>Email" json:"emails,omitempty"`
}

type xmlTelefono struct {
	Numero string `xml:"Número" json:"numero"` // el XSD usa la tilde en el nombre del elemento
	Clase  string `xml:"Clase" json:"clase,omitempty"`
}

type xmlEmail struct {
	Direccion string `xml:"Direccion" json:"direccion"`
	Clase     string `xml:"Clase" json:"clase,omitempty"`
}
