#!/usr/bin/env python3
"""Genera ficheros EIAC V06 sintéticos (datos ficticios) para el vault de ejemplo.

Cartera de 6 compañías con pólizas de los 24 ramos del catálogo, personas
físicas y jurídicas de 15 comunidades autónomas y recibos con efecto en
2024, 2025 y 2026 (lo que alimenta un juego de paneles DGSFP por
ejercicio).

- En cada ejercicio hay:
  - nueva producción;
  - cartera renovada;
  - anulaciones con extorno;
  - un recibo anulado;
  - recibos devueltos.
- Situación de cobro:
  - los recibos de 2024 y 2025 están liquidados (LI);
  - los de 2026 están cobrados (CO);
  - los pendientes (PE) son los de efecto posterior al 20/11/2026;
  - el único retenido (RE) es de 2026.

Hay también una colectiva de accidentes con certificados dados de alta en
2024, 2025 y 2026.

Es determinista: la misma versión genera siempre los mismos ficheros.

Uso: scripts/gen_eiac_ejemplo.py <directorio_salida>
Salida: 1_polizas_<cia>.xml y 2_recibos_<cia>.xml por compañía (los ficheros de
testdata/eiac/ejemplo se generan así).
"""
import calendar
import sys
from datetime import date
from pathlib import Path
from xml.sax.saxutils import escape

HOY = date(2026, 12, 16)
DESDE = date(2024, 1, 1)  # primer efecto de recibo generado
HASTA = date(2026, 12, 31)  # último: ejercicios 2024, 2025 y 2026
MED = "<DatosMediador><IdMediador><CodigoInterno>ME01</CodigoInterno><CodigoDGS>J9999</CodigoDGS></IdMediador></DatosMediador>"

NIF_LETRAS = "TRWAGMYFPDXBNJZSQVHLCKE"


def nif(n):
    return f"{n:08d}{NIF_LETRAS[n % 23]}"


def cif(letra, n):
    d = f"{n:07d}"
    pares = sum(int(d[i]) for i in (1, 3, 5))
    impares = 0
    for i in (0, 2, 4, 6):
        x = int(d[i]) * 2
        impares += x // 10 + x % 10
    ctrl = (10 - (pares + impares) % 10) % 10
    return f"{letra}{d}{ctrl}"


def f(d):
    return d.strftime("%Y-%m-%dT00:00:00")


def add_months(d, m):
    y, mo = divmod(d.month - 1 + m, 12)
    return date(d.year + y, mo + 1, min(d.day, calendar.monthrange(d.year + y, mo + 1)[1]))


# Clientes ---------------------------------------------------------------
# (clave, tipo, doc, nombre/razón, ap1, ap2, sexo, via, cp, poblacion, prov, tel, email)
CLIENTES = {
    "garcia": ("F", nif(10234567), "Laura", "García", "Moreno", "MU", "Alcalá", "28009", "Madrid", "28", "+34600111001", "laura.garcia@example.com"),
    "ferrer": ("F", nif(20456789), "Jordi", "Ferrer", "Puig", "HO", "Diagonal", "08019", "Barcelona", "08", "+34600111002", "jordi.ferrer@example.com"),
    "lopez": ("F", nif(30567890), "Carmen", "López", "Ruiz", "MU", "Colón", "46004", "Valencia", "46", "+34600111003", "carmen.lopez@example.com"),
    "romero": ("F", nif(40678901), "Antonio", "Romero", "Díaz", "HO", "Sierpes", "41004", "Sevilla", "41", "+34600111004", "antonio.romero@example.com"),
    "navarro": ("F", nif(50789012), "Isabel", "Navarro", "Gil", "MU", "Larios", "29005", "Málaga", "29", "+34600111005", "isabel.navarro@example.com"),
    "etxeberria": ("F", nif(60890123), "Mikel", "Etxeberria", "Arana", "HO", "Gran Vía", "48001", "Bilbao", "48", "+34600111006", "mikel.etxeberria@example.com"),
    "castro": ("F", nif(70901234), "Rosa", "Castro", "Varela", "MU", "Real", "15003", "A Coruña", "15", "+34600111007", "rosa.castro@example.com"),
    "santana": ("F", nif(81012345), "Yeray", "Santana", "Pérez", "HO", "Triana", "35002", "Las Palmas de Gran Canaria", "35", "+34600111008", "yeray.santana@example.com"),
    "martin": ("F", nif(91123456), "Pablo", "Martín", "Herrero", "HO", "Santiago", "47001", "Valladolid", "47", "+34600111009", "pablo.martin@example.com"),
    "talleres": ("J", cif("B", 5012345), "Talleres Ebro SL", "", "", "", "Coso", "50003", "Zaragoza", "50", "+34976000001", "admin@talleresebro.example.com"),
    "levante": ("J", cif("B", 4623456), "Transportes Levante SL", "", "", "", "Puerto", "46024", "Valencia", "46", "+34963000002", "flota@transleva.example.com"),
    "huerta": ("J", cif("B", 3034567), "Conservas La Huerta SA", "", "", "", "Mayor", "30001", "Murcia", "30", "+34968000003", "info@lahuerta.example.com"),
    "hotel": ("J", cif("A", 8045678), "Hotel Mediterrani SA", "", "", "", "Pau Claris", "08010", "Barcelona", "08", "+34932000004", "direccion@mediterrani.example.com"),
    "tecno": ("J", cif("B", 2856789), "Tecnologías Castellana SL", "", "", "", "Castellana", "28046", "Madrid", "28", "+34915000005", "rrhh@tecnocast.example.com"),
    # Ampliación multianual (2024-2026).
    "alvarez": ("F", nif(16234567), "Marta", "Álvarez", "Fernández", "MU", "Uría", "33003", "Oviedo", "33", "+34600111010", "marta.alvarez@example.com"),
    "vidal": ("F", nif(17345678), "Joan", "Vidal", "Riera", "HO", "Jaume III", "07012", "Palma", "07", "+34600111011", "joan.vidal@example.com"),
    "goni": ("F", nif(18456789), "Iñaki", "Goñi", "Echarri", "HO", "Estafeta", "31001", "Pamplona", "31", "+34600111012", "inaki.goni@example.com"),
    "saez": ("F", nif(19567890), "Pilar", "Sáez", "Ortega", "MU", "Comercio", "45001", "Toledo", "45", "+34600111013", "pilar.saez@example.com"),
    "pardo": ("F", nif(21678901), "Raúl", "Pardo", "Gómez", "HO", "Menacho", "06001", "Badajoz", "06", "+34600111014", "raul.pardo@example.com"),
    "ruiz": ("F", nif(22789012), "Nuria", "Ruiz", "Calvo", "MU", "Portales", "26001", "Logroño", "26", "+34600111015", "nuria.ruiz@example.com"),
    "cantabra": ("J", cif("B", 3912345), "Lácteos Cantabria SL", "", "", "", "Calvo Sotelo", "39002", "Santander", "39", "+34942000006", "admin@lacteoscant.example.com"),
    "asturfrio": ("J", cif("B", 3323456), "Asturfrío SA", "", "", "", "Corrida", "33206", "Gijón", "33", "+34985000007", "frio@asturfrio.example.com"),
    "balear": ("J", cif("A", 734567), "Hoteles Baleares SA", "", "", "", "Marítimo", "07014", "Palma", "07", "+34971000008", "reservas@hbaleares.example.com"),
    "navarra": ("J", cif("B", 3145678), "Construcciones Navarra SL", "", "", "", "Carlos III", "31002", "Pamplona", "31", "+34948000009", "obras@consnavarra.example.com"),
}

EMPLEADOS = [
    (nif(11111111), "Ana", "Serrano", "Vidal", "MU"),
    (nif(12222222), "David", "Ortiz", "Molina", "HO"),
    (nif(13333333), "Elena", "Rubio", "Cano", "MU"),
    (nif(14444444), "Sergio", "Marín", "Prieto", "HO"),
    (nif(15555555), "Lucía", "Iglesias", "Soto", "MU"),
    (nif(16666666), "Hugo", "Pascual", "Lozano", "HO"),
    (nif(17777777), "Clara", "Benítez", "Mora", "MU"),
    (nif(18888888), "Iván", "Gallego", "Rey", "HO"),
]
# Alta de cada certificado de la colectiva (los tres últimos, en 2025 y 2026).
ALTAS_COLECTIVA = [date(2024, 4, 1)] * 5 + [date(2025, 4, 1), date(2026, 4, 1), date(2026, 4, 1)]


# Contactos unificados (F6) ---------------------------------------------
# Personas que no son tomadoras de ninguna póliza: cónyuges, hijos y
# conductores que aparecen como asegurados, conductores o beneficiarios.
# (doc, nombre, ap1, ap2, sexo, teléfonos [(número, clase)], emails, (vía, cp, población, provincia))
OTROS = {
    "conyuge_garcia": (nif(23890123), "Javier", "Sanz", "Ortega", "HO", [("+34611222001", "MV")],
                       ["javier.sanz@example.com"], ("Alcalá", "28009", "Madrid", "28")),
    "hijo_garcia": (nif(24901234), "Daniel", "Sanz", "García", "HO", [("+34611222002", "MV")],
                    ["daniel.sanz@example.com"], ("Alcalá", "28009", "Madrid", "28")),
    "conyuge_romero": (nif(25012346), "Dolores", "Muñoz", "Vega", "MU", [("+34611222003", "MV"), ("+34954000123", "CS")],
                       ["dolores.munoz@example.com"], ("Sierpes", "41004", "Sevilla", "41")),
    "hijo_romero": (nif(26123457), "Álvaro", "Romero", "Muñoz", "HO", [("+34611222004", "MV")],
                    ["alvaro.romero@example.com"], ("Betis", "41010", "Sevilla", "41")),
    "hija_ferrer": (nif(27234568), "Martina", "Ferrer", "Soler", "MU", [("+34611222005", "MV")],
                    ["martina.ferrer@example.com"], ("Diagonal", "08019", "Barcelona", "08")),
    "conyuge_vidal": (nif(28345679), "Margalida", "Pons", "Riera", "MU", [("+34611222006", "MV")],
                      ["margalida.pons@example.com"], ("Jaume III", "07012", "Palma", "07")),
    "chofer_levante": (nif(29456780), "Vicente", "Soler", "Peris", "HO", [("+34611222007", "MV"), ("+34963000102", "TR")],
                       ["vicente.soler@transleva.example.com"], ("Puerto", "46024", "Valencia", "46")),
}

# Datos de contacto con que aparece una persona en una póliza concreta,
# distintos de los de CLIENTES / OTROS: el mismo NIF acumula así varios
# teléfonos, emails y domicilios (todos en la ficha y en su tarjeta; los
# principales son los de las pólizas en que es tomadora).
# ref = (clave, teléfonos | None, emails | None); None: los de siempre.
RELACIONADOS = {
    # Laura García: conductores en su coche (su hijo y Carmen López, otra
    # tomadora, con su móvil del trabajo).
    "MAP-AU-1001": {"conductores": [(("hijo_garcia", None, None), "OC", date(2022, 6, 1)),
                                    (("lopez", [("+34622333003", "MV")], ["carmen.lopez@trabajo.example.com"]), "OC", date(2005, 3, 1))]},
    # Laura García en otra compañía con otro teléfono y otro email; su
    # cónyuge y su hijo (con otro email) son beneficiarios.
    "MVI-VI-2002": {"tomador": ([("+34910111001", "TR")], ["laura.garcia@trabajo.example.com"]),
                    "beneficiarios": [("conyuge_garcia", None, None), ("hijo_garcia", None, ["dani.sanz@example.com"])]},
    "MVI-VI-2001": {"beneficiarios": [("conyuge_romero", None, None), ("hijo_romero", None, None)]},
    # Furgoneta de Transportes Levante: su chófer y Laura García como
    # conductora ocasional, con el teléfono y el email de la empresa.
    "GEN-AU-5002": {"conductores": [(("chofer_levante", None, None), "HA", date(2010, 9, 1)),
                                    (("garcia", [("+34963000101", "TR")], ["laura.garcia@transleva.example.com"]), "OC", date(2008, 2, 1))]},
    # Jordi Ferrer: su hija asegurada en su salud y conductora de su coche,
    # con otro móvil; él, con otro email en Mutua.
    "AXA-SA-4002": {"asegurado": ("hija_ferrer", None, None)},
    "MUT-AU-6001": {"tomador": (None, ["jordi@ferrerpuig.example.com"]),
                    "conductores": [(("hija_ferrer", [("+34622333005", "MV")], None), "OC", date(2023, 7, 1))]},
    "MAP-MR-1009": {"asegurado": ("conyuge_vidal", None, None)},
}


def domicilio(via, cp, pob, prov):
    return (f"<Domicilio><NombreVia>{escape(via)}</NombreVia><CodigoPostal>{cp}</CodigoPostal><Poblacion>{escape(pob)}</Poblacion>"
            f"<Provincia>{prov}</Provincia><ClaseVia>Calle</ClaseVia><OtrosDatosVia>Número 10</OtrosDatosVia><Pais>ESP</Pais></Domicilio>")


def datos_contacto(tels, emails):
    t = "".join(f"<Telefono><Número>{n}</Número><Clase>{c}</Clase></Telefono>" for n, c in tels)
    e = "".join(f"<Email><Direccion>{m}</Direccion></Email>" for m in emails)
    return (f"<DatosContacto>{f'<Telefonos>{t}</Telefonos>' if t else ''}"
            f"{f'<Emails>{e}</Emails>' if e else ''}</DatosContacto>")


def pf_ref(ref):
    """Persona física (contenido de tipo_personafisica) de una referencia de RELACIONADOS."""
    clave, tels, emails = ref
    if clave in OTROS:
        doc, n, a1, a2, sx, t0, e0, dom = OTROS[clave]
    else:
        t, doc, n, a1, a2, sx, via, cp, pob, prov, tel, mail = CLIENTES[clave]
        t0, e0, dom = [(tel, "MV")], [mail], (via, cp, pob, prov)
    return (f"{pf_simple(doc, n, a1, a2, sx)}{domicilio(*dom)}"
            f"{datos_contacto(tels if tels is not None else t0, emails if emails is not None else e0)}")


def persona(clave, contacto=True, alt=None):
    t, doc, n, a1, a2, sx, via, cp, pob, prov, tel, mail = CLIENTES[clave]
    dom = domicilio(via, cp, pob, prov)
    tels, emails = [(tel, "MV" if t == "F" else "CS")], [mail]
    if alt:
        tels = alt[0] if alt[0] is not None else tels
        emails = alt[1] if alt[1] is not None else emails
    cont = datos_contacto(tels, emails) if contacto else ""
    if t == "F":
        return (f"<PersonaFisica><TipoIdentificacion>NI</TipoIdentificacion><IdPersona>{doc}</IdPersona><Nombre>{n}</Nombre>"
                f"<Apellido1>{a1}</Apellido1><Apellido2>{a2}</Apellido2><Sexo>{sx}</Sexo>{dom}{cont}</PersonaFisica>")
    return (f"<PersonaJuridica><TipoIdentificacion>CI</TipoIdentificacion><IdPersona>{doc}</IdPersona>"
            f"<RazonSocial>{escape(n)}</RazonSocial>{dom}{cont}</PersonaJuridica>")


def pf_simple(doc, n, a1, a2, sx):
    return (f"<TipoIdentificacion>NI</TipoIdentificacion><IdPersona>{doc}</IdPersona><Nombre>{n}</Nombre>"
            f"<Apellido1>{a1}</Apellido1><Apellido2>{a2}</Apellido2><Sexo>{sx}</Sexo>")


RAMOS = {
    "111": "Vida", "121": "Nupcialidad y natalidad", "211": "Accidentes", "221": "Enfermedad",
    "231": "Vehículos terrestres", "241": "Vehículos ferroviarios", "251": "Vehículos aéreos",
    "261": "Vehículos marítimos, lacustres y fluviales", "271": "Mercancías transportadas",
    "272": "Mercancías transportadas (modalidad 2)", "273": "Mercancías transportadas (modalidad 3)",
    "281": "Incendio y elementos naturales", "282": "Incendio y elementos naturales (modalidad 2)",
    "291": "Otros daños a los bienes", "2101": "Responsabilidad civil en vehículos terrestres automóviles",
    "2111": "Responsabilidad civil en vehículos aéreos",
    "2121": "Responsabilidad civil en vehículos marítimos, lacustres y fluviales",
    "2131": "Responsabilidad civil en general", "2141": "Crédito", "2151": "Caución",
    "2161": "Pérdidas pecuniarias diversas", "2171": "Defensa jurídica", "2181": "Asistencia", "2191": "Decesos",
}
MESES = {"AN": 12, "SE": 6, "TR": 3, "ME": 1}

# Pólizas ----------------------------------------------------------------
# (compañía, número, ramo, tomador, efecto inicial, fracción, prima anual, riesgo, extra)
POLIZAS = [
    ("C0058", "MAP-AU-1001", "2101", "garcia", date(2023, 3, 1), "TR", 520.00, "Turismo 4321-KLM", {}),
    ("C0058", "MAP-MR-1002", "281", "lopez", date(2025, 5, 10), "AN", 310.40, "Vivienda habitual", {}),
    ("C0058", "MAP-MR-1003", "281", "hotel", date(2022, 1, 1), "AN", 4850.00, "Edificio hotel", {}),
    ("C0511", "MVI-VI-2001", "111", "romero", date(2021, 6, 1), "SE", 640.00, "Vida riesgo", {}),
    ("C0511", "MVI-VI-2002", "111", "garcia", date(2025, 9, 15), "TR", 380.00, "Vida riesgo hipoteca", {}),
    ("C0109", "ALZ-RC-3001", "2131", "talleres", date(2024, 2, 1), "AN", 1290.00, "RC explotación taller", {}),
    ("C0109", "ALZ-MR-3002", "281", "navarro", date(2025, 11, 1), "AN", 275.60, "Vivienda habitual", {}),
    ("C0109", "ALZ-AU-3003", "2101", "etxeberria", date(2023, 7, 1), "AN", 610.00, "Turismo 9876-BCD",
     {"anulada": date(2025, 10, 1)}),
    ("C0723", "AXA-SA-4002", "221", "ferrer", date(2025, 1, 15), "ME", 1140.00, "Asistencia sanitaria", {}),
    ("C0072", "GEN-DE-5001", "2191", "castro", date(2019, 3, 1), "TR", 236.00, "Decesos familiar", {}),
    ("C0072", "GEN-AU-5002", "2101", "levante", date(2025, 6, 1), "SE", 3420.00, "Furgoneta 7788-FGH", {}),
    ("C0072", "GEN-RC-5003", "2131", "huerta", date(2025, 3, 15), "AN", 2150.00, "RC productos", {}),
    ("M0083", "MUT-AU-6001", "2101", "ferrer", date(2024, 10, 1), "AN", 495.00, "Turismo 1122-HJK", {}),
    ("M0083", "MUT-SA-6002", "221", "santana", date(2023, 1, 1), "TR", 960.00, "Asistencia sanitaria", {}),
    ("M0083", "MUT-AU-6003", "2101", "martin", date(2025, 12, 20), "AN", 455.00, "Turismo 5566-LMN", {}),
]
# Resto de ramos del catálogo (db/seed/01_ramos.sql): una póliza por ramo.
POLIZAS += [
    ("C0058", "MAP-VT-1004", "231", "garcia", date(2024, 5, 1), "AN", 380.00, "Turismo 3344-PQR", {}),
    ("C0058", "MAP-EM-1005", "261", "lopez", date(2025, 7, 1), "AN", 690.00, "Velero Brisa", {}),
    ("C0058", "MAP-RE-1006", "2121", "lopez", date(2025, 7, 1), "AN", 145.00, "RC velero Brisa", {}),
    ("C0058", "MAP-AS-1007", "2181", "navarro", date(2025, 4, 1), "AN", 89.00, "Asistencia en viaje anual", {}),
    ("C0109", "ALZ-FE-3004", "241", "levante", date(2023, 9, 1), "AN", 2780.00, "Vagones plataforma", {}),
    ("C0109", "ALZ-TR-3005", "271", "levante", date(2025, 2, 1), "TR", 1640.00, "Mercancías en flota propia", {}),
    ("C0109", "ALZ-TR-3006", "272", "huerta", date(2024, 6, 1), "SE", 2230.00, "Exportación de conservas", {}),
    ("C0109", "ALZ-TR-3007", "273", "huerta", date(2025, 8, 1), "AN", 870.00, "Importación de materias primas", {}),
    ("C0723", "AXA-AE-4003", "251", "tecno", date(2024, 3, 1), "AN", 3150.00, "Avioneta EC-ABC", {}),
    ("C0723", "AXA-RA-4004", "2111", "tecno", date(2024, 3, 1), "AN", 940.00, "RC avioneta EC-ABC", {}),
    ("C0723", "AXA-IN-4005", "282", "talleres", date(2022, 11, 1), "AN", 1980.00, "Nave industrial", {}),
    ("C0723", "AXA-OD-4006", "291", "hotel", date(2025, 10, 1), "AN", 1320.00, "Avería de maquinaria", {}),
    ("C0072", "GEN-CR-5004", "2141", "huerta", date(2023, 1, 1), "TR", 4200.00, "Crédito a clientes", {}),
    ("C0072", "GEN-CA-5005", "2151", "talleres", date(2025, 5, 15), "AN", 760.00, "Caución obra pública", {}),
    ("C0072", "GEN-PP-5006", "2161", "hotel", date(2024, 12, 1), "AN", 2540.00, "Pérdida de beneficios", {}),
    ("M0083", "MUT-DJ-6004", "2171", "martin", date(2025, 2, 20), "AN", 120.00, "Defensa jurídica familiar", {}),
    ("M0083", "MUT-NA-6005", "121", "santana", date(2022, 9, 1), "SE", 420.00, "Seguro de natalidad", {}),
]
# Ampliación multianual: nueva producción en 2024, 2025 y 2026, cartera
# anterior y anulaciones en cada ejercicio.
POLIZAS += [
    # Nueva producción 2024.
    ("C0058", "MAP-AU-1008", "2101", "alvarez", date(2024, 1, 15), "SE", 610.00, "Turismo 7711-MNP", {}),
    ("C0058", "MAP-MR-1009", "281", "vidal", date(2024, 4, 1), "AN", 365.00, "Vivienda habitual", {}),
    ("C0511", "MVI-VI-2003", "111", "goni", date(2024, 2, 1), "ME", 540.00, "Vida riesgo", {}),
    ("C0109", "ALZ-RC-3008", "2131", "navarra", date(2024, 6, 15), "AN", 3150.00, "RC construcción", {}),
    ("C0723", "AXA-SA-4007", "221", "saez", date(2024, 9, 1), "ME", 1020.00, "Asistencia sanitaria", {}),
    ("C0072", "GEN-MR-5007", "281", "balear", date(2024, 5, 1), "AN", 7400.00, "Hotel Playa", {}),
    ("M0083", "MUT-AU-6006", "2101", "pardo", date(2024, 7, 1), "AN", 430.00, "Turismo 2233-QRS", {}),
    # Nueva producción 2024 anulada en 2024 (extorno en 2024).
    ("C0072", "GEN-AU-5008", "2101", "ruiz", date(2024, 3, 1), "AN", 520.00, "Turismo 4455-TUV",
     {"anulada": date(2024, 9, 1)}),
    # Nueva producción 2025.
    ("C0058", "MAP-DE-1010", "2191", "pardo", date(2025, 1, 1), "TR", 312.00, "Decesos familiar", {}),
    ("C0511", "MVI-VI-2004", "111", "ruiz", date(2025, 3, 1), "AN", 290.00, "Vida riesgo", {}),
    ("C0109", "ALZ-IN-3009", "281", "cantabra", date(2025, 6, 1), "AN", 5200.00, "Fábrica de lácteos", {}),
    ("C0723", "AXA-TR-4008", "271", "asturfrio", date(2025, 9, 1), "TR", 2600.00, "Transporte frigorífico", {}),
    ("C0072", "GEN-RC-5009", "2131", "balear", date(2025, 2, 1), "AN", 2900.00, "RC hotelera", {}),
    ("M0083", "MUT-SA-6007", "221", "vidal", date(2025, 5, 1), "ME", 780.00, "Asistencia sanitaria", {}),
    # Nueva producción 2025 anulada en 2026.
    ("C0109", "ALZ-AU-3010", "2101", "goni", date(2025, 4, 1), "AN", 575.00, "Turismo 6677-WXY",
     {"anulada": date(2026, 2, 1)}),
    # Nueva producción 2026.
    ("C0058", "MAP-AU-1011", "2101", "saez", date(2026, 2, 1), "AN", 495.00, "Turismo 8899-BCF", {}),
    ("C0511", "MVI-VI-2005", "111", "alvarez", date(2026, 3, 1), "SE", 460.00, "Vida riesgo hipoteca", {}),
    ("C0109", "ALZ-CA-3011", "2151", "navarra", date(2026, 1, 15), "AN", 1450.00, "Caución licitación", {}),
    ("C0723", "AXA-MR-4009", "281", "pardo", date(2026, 5, 1), "AN", 298.00, "Vivienda habitual", {}),
    ("C0072", "GEN-AS-5010", "2181", "vidal", date(2026, 6, 1), "AN", 95.00, "Asistencia en viaje anual", {}),
    ("M0083", "MUT-DJ-6008", "2171", "goni", date(2026, 4, 15), "AN", 135.00, "Defensa jurídica", {}),
    ("M0083", "MUT-OD-6009", "291", "cantabra", date(2026, 7, 1), "AN", 1680.00, "Avería de maquinaria", {}),
    # Cartera anterior de los nuevos clientes.
    ("C0058", "MAP-DE-1012", "2191", "alvarez", date(2018, 5, 1), "AN", 260.00, "Decesos individual", {}),
    ("C0723", "AXA-AU-4010", "2101", "asturfrio", date(2021, 10, 1), "TR", 5800.00, "Camión 1357-JKL", {}),
    ("C0072", "GEN-CR-5011", "2141", "cantabra", date(2022, 2, 1), "TR", 3600.00, "Crédito a clientes", {}),
    ("M0083", "MUT-MR-6010", "281", "saez", date(2020, 11, 1), "AN", 340.00, "Vivienda habitual", {}),
    # Cartera anterior anulada en 2025.
    ("C0511", "MVI-VI-2006", "111", "pardo", date(2020, 1, 1), "AN", 410.00, "Vida riesgo",
     {"anulada": date(2025, 7, 1)}),
]
# Colectiva de accidentes de AXA: un certificado por empleado.
for i, (emp, alta) in enumerate(zip(EMPLEADOS, ALTAS_COLECTIVA), 1):
    POLIZAS.append(("C0723", "AXA-AC-4001", "211", "tecno", alta, "AN", 180.00 + 15 * i,
                    "Accidentes convenio", {"cert": f"{i:03d}", "empleado": emp}))


def datos_poliza(cia, num, ramo, extra):
    cert = f"<IdAplicacion>{extra['cert']}</IdAplicacion>" if "cert" in extra else ""
    return (f"<DatosPoliza><IdPoliza>{num}</IdPoliza>{cert}{MED}"
            f"<CodigoEntidad><CodigoInterno>EA01</CodigoInterno><CodigoDGS>{cia}</CodigoDGS></CodigoEntidad>"
            f"<DatosRamo><RamoDGS>{ramo}</RamoDGS><RamoEntidad>R{ramo}</RamoEntidad><DescripcionRamo>{RAMOS[ramo]}</DescripcionRamo></DatosRamo></DatosPoliza>")


def periodo_actual(ini, frac, hasta):
    """Efecto y vencimiento de la anualidad en curso a fecha `hasta`."""
    efecto = ini
    while add_months(efecto, 12) <= hasta:
        efecto = add_months(efecto, 12)
    return efecto, add_months(efecto, 12)


def riesgo(ramo, desc, tomador, extra, ini, prima, rel):
    t = CLIENTES[tomador]
    if ramo in ("2101", "231"):
        conds = "".join(f"<Conductor><DatosConductor>{pf_ref(ref)}</DatosConductor><ClaseConductor>{clase}</ClaseConductor>"
                        f"<FechaPermiso>{f(permiso)}</FechaPermiso></Conductor>"
                        for ref, clase, permiso in rel.get("conductores", []))
        det = (f"<RiesgoAutos><Vehiculo><Matricula>{desc.split()[-1].replace('-', '')}</Matricula><ClaseVehiculo>AU</ClaseVehiculo>"
               f"<Marca>Marca</Marca><Modelo>Modelo</Modelo></Vehiculo>{f'<Conductores>{conds}</Conductores>' if conds else ''}</RiesgoAutos>")
    elif ramo == "281":
        _, _, _, _, _, _, via, cp, pob, prov, _, _ = t
        det = (f"<RiesgoHogar><SituacionRiesgo><NombreVia>{escape(via)}</NombreVia><CodigoPostal>{cp}</CodigoPostal><Poblacion>{escape(pob)}</Poblacion>"
               f"<Provincia>{prov}</Provincia><ClaseVia>Calle</ClaseVia><OtrosDatosVia>Número 10</OtrosDatosVia><Pais>ESP</Pais></SituacionRiesgo>"
               f"<Capitales><Capital><Bien>CONTINENTE</Bien><ModalidadValoracion>PR</ModalidadValoracion><Importe>200000</Importe></Capital></Capitales>"
               f"<ClaseInmueble>{'CA' if t[0] == 'F' else 'UU'}</ClaseInmueble><UsoInmueble>HA</UsoInmueble></RiesgoHogar>")
    elif ramo in ("111", "121"):
        det = f"<RiesgoVida><Persona>{pf_simple(t[1], t[2], t[3], t[4], t[5])}</Persona></RiesgoVida>"
    elif ramo == "221":
        det = f"<RiesgoSalud><Persona>{pf_simple(t[1], t[2], t[3], t[4], t[5])}</Persona></RiesgoSalud>"
    elif ramo == "211":
        doc, n, a1, a2, sx = extra["empleado"]
        det = f"<RiesgoAccidentes><Persona>{pf_simple(doc, n, a1, a2, sx)}</Persona><IdAplicacion>{extra['cert']}</IdAplicacion></RiesgoAccidentes>"
    else:
        det = f"<OtrosRiesgos><NombreRiesgo>RAMO {ramo}</NombreRiesgo><DescripcionRiesgo>{escape(desc)}</DescripcionRiesgo></OtrosRiesgos>"
    return (f"<DatosRiesgos><Riesgo><DescripcionRiesgo>{escape(desc)}</DescripcionRiesgo><FechaInicio>{f(ini)}</FechaInicio>{det}"
            f"<DatosCoberturas><Cobertura><IdCobertura>COB01</IdCobertura><DescripcionCobertura>Cobertura básica</DescripcionCobertura>"
            f"<ModalidadValoracion>PR</ModalidadValoracion><DatosImportes><PrimaTotal>{prima:.2f}</PrimaTotal></DatosImportes></Cobertura></DatosCoberturas>"
            f"{beneficiarios(rel)}</Riesgo></DatosRiesgos>")


def beneficiarios(rel):
    bs = "".join(f"<Beneficiario><Persona><PersonaFisica>{pf_ref(ref)}</PersonaFisica></Persona><Orden>{i}</Orden></Beneficiario>"
                 for i, ref in enumerate(rel.get("beneficiarios", []), 1))
    return f"<Beneficiarios>{bs}</Beneficiarios>" if bs else ""


def poliza_xml(p):
    cia, num, ramo, tom, ini, frac, prima, desc, extra = p
    anulada = extra.get("anulada")
    ref = anulada if anulada else HOY
    efecto, venc = periodo_actual(ini, frac, ref)
    nueva = efecto == ini
    if anulada:
        sit, clase, fsit = "AN", "AN", anulada
    else:
        sit, clase, fsit = "EV", "NP" if nueva else "CA", efecto
    rel = RELACIONADOS.get(num, {}) if "cert" not in extra else {}
    asegurado = ""
    if "asegurado" in rel:
        asegurado = f"<Asegurado><PersonaFisica>{pf_ref(rel['asegurado'])}</PersonaFisica></Asegurado>"
    if ramo == "211":
        doc, n, a1, a2, sx = extra["empleado"]
        asegurado = f"<Asegurado><PersonaFisica>{pf_simple(doc, n, a1, a2, sx)}</PersonaFisica></Asegurado>"
    neta = round(prima / 1.08, 2)
    return (f"<Poliza>{datos_poliza(cia, num, ramo, extra)}<SituacionPoliza>{sit}</SituacionPoliza><ClasePoliza>{clase}</ClasePoliza>"
            f"<Fechas><FechaSituacion>{f(fsit)}</FechaSituacion><FechaEfectoInicial>{f(ini)}</FechaEfectoInicial>"
            f"<FechaEfectoActual>{f(efecto)}</FechaEfectoActual><FechaVencimiento>{f(venc)}</FechaVencimiento>"
            f"<FechaEmision>{f(ini)}</FechaEmision></Fechas><DuracionPoliza>RE</DuracionPoliza>"
            f"{riesgo(ramo, desc, tom, extra, ini, prima, rel)}"
            f"<DatosImportes><Importes><PrimaTotal>{prima:.2f}</PrimaTotal><PrimaNeta>{neta:.2f}</PrimaNeta></Importes></DatosImportes>"
            f"<FraccionPago>{frac}</FraccionPago>"
            f"<GestionCobro><ClaseGestion>CO</ClaseGestion><DatosFormaPago><ClaseFormaPago>CC</ClaseFormaPago>"
            f"<DatosCuentaCorriente><IBAN>ES0000000000000000000000</IBAN></DatosCuentaCorriente></DatosFormaPago></GestionCobro>"
            f"<Tomador>{persona(tom, alt=rel.get('tomador'))}</Tomador>{asegurado}</Poliza>")


COMISION = {"2101": 0.10, "281": 0.18, "111": 0.12, "211": 0.15, "221": 0.08, "2131": 0.15, "2191": 0.20}
DEVUELTOS = {("MAP-AU-1001", date(2026, 9, 1)), ("MUT-SA-6002", date(2026, 7, 1)), ("AXA-SA-4002", date(2026, 11, 15)),
             ("MAP-AU-1001", date(2024, 6, 1)), ("AXA-SA-4007", date(2025, 3, 1)), ("MUT-SA-6007", date(2026, 10, 1))}
# Recibos anulados (no cuentan en la DGSFP): uno por ejercicio.
ANULADOS = {("GEN-DE-5001", date(2024, 6, 1)), ("MVI-VI-2003", date(2025, 8, 1)), ("MUT-SA-6002", date(2026, 4, 1))}
# Retenidos en la compañía (RE: pendientes para el cliente).
RETENIDOS = {("AXA-AU-4010", date(2026, 10, 1))}


def recibos(p):
    """Recibos con efecto desde DESDE (y desde el alta) hasta HOY + 30 días, sin pasar de HASTA."""
    cia, num, ramo, tom, ini, frac, prima, desc, extra = p
    paso = MESES[frac]
    imp = prima * paso / 12
    out, n, efecto = [], 0, ini
    anulada = extra.get("anulada")
    while efecto <= min(add_months(HOY, 1), HASTA):
        fin = add_months(efecto, paso)
        if efecto >= DESDE and not (anulada and efecto >= anulada):
            n += 1
            clase = "NP" if efecto < add_months(ini, 12) else "CA"
            if efecto > date(2026, 11, 20):
                sit, fsit = "PE", efecto
            elif (num, efecto) in ANULADOS:
                sit, fsit = "AN", efecto
            elif (num, efecto) in RETENIDOS:
                sit, fsit = "RE", add_months(efecto, 1)
            elif (num, efecto) in DEVUELTOS:
                sit, fsit = "DE", add_months(efecto, 0)
            elif efecto < date(2026, 1, 1):
                sit, fsit = "LI", add_months(efecto, 1)
            else:
                sit, fsit = "CO", efecto
            out.append((efecto, fin, clase, sit, fsit, imp))
        efecto = fin
    if anulada:
        # Extorno de la parte no consumida de la anualidad anulada.
        ultimo = max(e for e, *_ in out)
        venc = add_months(ultimo, 12)
        dias = (venc - anulada).days / (venc - ultimo).days
        out.append((anulada, venc, "EX", "LI", anulada, -round(imp * dias, 2)))
    xs = []
    for i, (efecto, fin, clase, sit, fsit, importe) in enumerate(out, 1):
        cert = extra.get("cert", "")
        rid = f"{num}{'-' + cert if cert else ''}-R{i:02d}"
        neta = round(importe / 1.08, 2)
        com = round(neta * COMISION.get(ramo, 0.12), 2)
        xs.append(
            f"<Recibo>{datos_poliza(cia, num, ramo, extra)}<DatosRecibo><IdRecibo>{rid}</IdRecibo>"
            f"<SituacionRecibo>{sit}</SituacionRecibo><ClaseRecibo>{clase}</ClaseRecibo>"
            f"<Fechas><FechaSituacion>{f(fsit)}</FechaSituacion><FechaEfectoInicial>{f(ini)}</FechaEfectoInicial>"
            f"<FechaEfectoActual>{f(efecto)}</FechaEfectoActual><FechaVencimiento>{f(fin)}</FechaVencimiento>"
            f"<FechaEmision>{f(efecto)}</FechaEmision></Fechas><GestionCobro><ClaseGestion>CO</ClaseGestion></GestionCobro>"
            f"<DatosImportes><Importes><PrimaTotal>{importe:.2f}</PrimaTotal><PrimaNeta>{neta:.2f}</PrimaNeta></Importes></DatosImportes>"
            f"<DatosComisiones><Comision><NumeroOrden>1</NumeroOrden><ClaseComision>ME</ClaseComision>"
            f"<ComisionBruta>{com:.2f}</ComisionBruta><ComisionLiquida>{com:.2f}</ComisionLiquida></Comision></DatosComisiones>"
            f"<MovimientosRecibo><Movimiento><NumeroOrden>1</NumeroOrden><ClaseMovimiento>EM</ClaseMovimiento>"
            f"<FechaMovimiento>{f(efecto)}</FechaMovimiento></Movimiento></MovimientosRecibo></DatosRecibo></Recibo>")
    return xs


def fichero(cia, clave, objetos, nombre_clase):
    return (f'<?xml version="1.0" encoding="UTF-8"?>\n<!-- Fichero EIAC V06 SINTÉTICO para el vault de ejemplo de CorreduCloud. Datos ficticios. -->\n'
            f'<ProcesosEIAC xmlns="http://www.tirea.es/EIAC/ProcesosEIAC">\n<Cabecera><FechaCreacion>{f(HOY)}</FechaCreacion>'
            f"<Emisor><CodigoInterno>EA01</CodigoInterno><CodigoDGS>{cia}</CodigoDGS></Emisor>"
            f"<Receptor><CodigoInterno>ME01</CodigoInterno><CodigoDGS>J9999</CodigoDGS></Receptor>"
            f"<DatosProcesos><DetalleProcesos><DetalleProceso><{nombre_clase}>{clave}</{nombre_clase}><Transaccion>OR</Transaccion><Periodo>TR</Periodo>"
            f"</DetalleProceso></DetalleProcesos></DatosProcesos><Version>6.0</Version></Cabecera>\n<Objetos>\n"
            + "\n".join(objetos) + "\n</Objetos>\n</ProcesosEIAC>\n")


def main():
    if len(sys.argv) != 2:
        sys.exit("uso: gen_eiac_ejemplo.py <directorio_salida>")
    out = Path(sys.argv[1])
    numeros = {p[1] for p in POLIZAS}
    assert set(RELACIONADOS) <= numeros, set(RELACIONADOS) - numeros
    out.mkdir(parents=True, exist_ok=True)
    total_p = total_r = 0
    for cia in sorted({p[0] for p in POLIZAS}):
        ps = [p for p in POLIZAS if p[0] == cia]
        rs = [r for p in ps for r in recibos(p)]
        (out / f"1_polizas_{cia}.xml").write_text(fichero(cia, "CA", [poliza_xml(p) for p in ps], "ClasePoliza"), encoding="utf-8")
        (out / f"2_recibos_{cia}.xml").write_text(fichero(cia, "MO", rs, "ClaseRecibo"), encoding="utf-8")
        total_p += len(ps)
        total_r += len(rs)
    anios = {}
    for p in POLIZAS:
        for r in recibos(p):
            a = r[r.index("<FechaEfectoActual>") + 19:][:4]
            anios[a] = anios.get(a, 0) + 1
    print(f"pólizas={total_p} recibos={total_r} por_ejercicio={dict(sorted(anios.items()))}")


if __name__ == "__main__":
    main()
