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
import hashlib
import random
import sys
from datetime import date, timedelta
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


# Cartera ampliada (simiente base) ---------------------------------------
# Clientes y pólizas generados de forma determinista (random.Random con
# semilla fija) sobre la cartera curada de arriba, que no cambia: hasta 100
# tomadores y 400 pólizas con efecto entre 2015 y 2026.
RND = random.Random(20261216)
OBJ_TOMADORES = 100
OBJ_POLIZAS = 400

NOMBRES_M = ["Alberto", "Andrés", "Ángel", "Carlos", "Diego", "Eduardo", "Enrique", "Fernando", "Francisco", "Gonzalo",
             "Guillermo", "Ignacio", "Jaime", "Jesús", "Jorge", "José", "Juan", "Luis", "Manuel", "Marcos", "Miguel",
             "Óscar", "Pedro", "Rafael", "Ramón", "Ricardo", "Roberto", "Rubén", "Salvador", "Tomás", "Víctor", "Xavier"]
NOMBRES_F = ["Adriana", "Alicia", "Amparo", "Beatriz", "Carla", "Cristina", "Eva", "Gloria", "Inés", "Irene", "Julia",
             "Lorena", "María", "Mercedes", "Mónica", "Natalia", "Noelia", "Olga", "Patricia", "Paula", "Raquel",
             "Rocío", "Sara", "Silvia", "Sofía", "Susana", "Teresa", "Verónica", "Virginia", "Yolanda"]
APELLIDOS = ["Aguilar", "Alonso", "Arias", "Blanco", "Bravo", "Caballero", "Campos", "Cano", "Carmona", "Castillo",
             "Cortés", "Crespo", "Cruz", "Delgado", "Domínguez", "Durán", "Esteban", "Fuentes", "Garrido", "Gil",
             "Giménez", "Guerrero", "Hernández", "Herrera", "Ibáñez", "Jiménez", "León", "Lorenzo", "Lozano", "Medina",
             "Méndez", "Molina", "Montero", "Mora", "Morales", "Moreno", "Núñez", "Ortega", "Parra", "Peña", "Prieto",
             "Ramos", "Reyes", "Rojas", "Rubio", "Sáez", "Santos", "Suárez", "Torres", "Vargas", "Vázquez", "Vega"]
EMPRESAS = ["Distribuciones", "Talleres", "Construcciones", "Transportes", "Panadería", "Clínica Dental", "Asesoría",
            "Ferretería", "Bodegas", "Gestoría", "Instalaciones", "Carpintería", "Óptica", "Farmacia", "Imprenta"]
APELLIDOS_EMPRESA = ["del Norte", "Ibérica", "Levantina", "del Sur", "Atlántica", "Central", "Mediterránea",
                     "Cantábrica", "Castellana", "Andaluza", "Aragonesa", "Gallega", "Balear", "Canaria", "Riojana"]
# (vía, CP, población, provincia)
LOCALIDADES = [
    ("Alcalá", "28014", "Madrid", "28"), ("Serrano", "28006", "Madrid", "28"), ("Mayor", "28801", "Alcalá de Henares", "28"),
    ("Aragó", "08011", "Barcelona", "08"), ("Rambla", "08202", "Sabadell", "08"), ("Ruzafa", "46006", "Valencia", "46"),
    ("San Vicente", "03004", "Alicante", "03"), ("Asunción", "41011", "Sevilla", "41"), ("Ancha", "11001", "Cádiz", "11"),
    ("Recogidas", "18005", "Granada", "18"), ("Cruz Conde", "14001", "Córdoba", "14"), ("Ercilla", "48011", "Bilbao", "48"),
    ("Avenida", "20004", "San Sebastián", "20"), ("Independencia", "50004", "Zaragoza", "50"), ("Uría", "33003", "Oviedo", "33"),
    ("Toro", "37002", "Salamanca", "37"), ("Zorrilla", "47006", "Valladolid", "47"), ("Bordadores", "36202", "Vigo", "36"),
    ("Libreros", "15704", "Santiago de Compostela", "15"), ("Traperia", "30001", "Murcia", "30"), ("Castilla", "39009", "Santander", "39"),
    ("Mesones", "44001", "Teruel", "44"), ("Ramblas", "38001", "Santa Cruz de Tenerife", "38"), ("Constitución", "06800", "Mérida", "06"),
    ("Paz", "10003", "Cáceres", "10"), ("Comercio", "45001", "Toledo", "45"), ("Sant Miquel", "07002", "Palma", "07"),
]

GENERADOS = []  # claves de los clientes generados
_docs = {c[1] for c in CLIENTES.values()} | {o[0] for o in OTROS.values()} | {e[0] for e in EMPLEADOS}
_n_cliente = 0
while len(CLIENTES) < OBJ_TOMADORES:
    _n_cliente += 1
    via, cp, pob, prov = RND.choice(LOCALIDADES)
    if RND.random() < 0.25:
        letra = RND.choice("AB")
        doc = cif(letra, 4000000 + _n_cliente * 7331 % 3000000)
        razon = f"{RND.choice(EMPRESAS)} {RND.choice(APELLIDOS_EMPRESA)} {'SA' if letra == 'A' else 'SL'}"
        slug = razon.split()[0].lower()
        datos = ("J", doc, razon, "", "", "", via, cp, pob, prov, f"+349{RND.randrange(10000000, 99999999)}",
                 f"info{_n_cliente}@{slug}.example.com")
    else:
        mujer = RND.random() < 0.5
        nombre = RND.choice(NOMBRES_F if mujer else NOMBRES_M)
        a1, a2 = RND.sample(APELLIDOS, 2)
        doc = nif(32000000 + _n_cliente * 104729 % 60000000)
        usuario = f"{nombre}.{a1}{_n_cliente}".lower()
        for a, b in zip("áéíóúñü", "aeiounu"):
            usuario = usuario.replace(a, b)
        datos = ("F", doc, nombre, a1, a2, "MU" if mujer else "HO", via, cp, pob, prov,
                 f"+346{RND.randrange(10000000, 99999999)}", f"{usuario}@example.com")
    if doc in _docs:
        continue
    _docs.add(doc)
    clave = f"gen{_n_cliente:03d}"
    CLIENTES[clave] = datos
    GENERADOS.append(clave)

# (ramo, peso, solo personas físicas, prima mínima, prima máxima, descripción)
RAMOS_GEN = [
    ("2101", 30, False, 280, 1400, "Turismo"), ("281", 20, False, 180, 3200, "Vivienda habitual"),
    ("221", 9, True, 480, 1600, "Asistencia sanitaria"), ("111", 8, True, 180, 900, "Vida riesgo"),
    ("2191", 8, True, 150, 450, "Decesos familiar"), ("2131", 6, False, 600, 4200, "RC general"),
    ("2181", 4, True, 60, 140, "Asistencia en viaje"), ("2171", 4, False, 90, 240, "Defensa jurídica"),
    ("291", 4, False, 400, 2600, "Avería de maquinaria"), ("282", 3, False, 900, 5400, "Nave industrial"),
    ("231", 2, False, 250, 700, "Turismo"), ("2151", 2, False, 500, 2500, "Caución"),
]
ABREV = {"2101": "AU", "281": "MR", "221": "SA", "111": "VI", "2191": "DE", "2131": "RC", "2181": "AS",
         "2171": "DJ", "291": "OD", "282": "IN", "231": "VT", "2151": "CA"}
PREFIJO = {"C0058": "MAP", "C0072": "GEN", "C0109": "ALZ", "C0511": "MVI", "C0723": "AXA", "M0083": "MUT"}
GENERADAS = set()  # números de las pólizas generadas


def _matricula():
    return f"{RND.randrange(1000, 9999)}-{''.join(RND.choice('BCDFGHJKLMNPRSTVWXYZ') for _ in range(3))}"


_n_poliza = 0
while len(POLIZAS) < OBJ_POLIZAS:
    _n_poliza += 1
    tom = GENERADOS[_n_poliza % len(GENERADOS)] if _n_poliza <= len(GENERADOS) else RND.choice(GENERADOS)
    fisica = CLIENTES[tom][0] == "F"
    opciones = [r for r in RAMOS_GEN if fisica or not r[2]]
    ramo, _, _, pmin, pmax, desc = RND.choices(opciones, weights=[r[1] for r in opciones])[0]
    cia = "C0511" if ramo == "111" and RND.random() < 0.6 else RND.choice(["C0058", "C0072", "C0109", "C0723", "M0083"])
    anio = RND.choices([RND.randrange(2015, 2024), 2024, 2025, 2026], weights=[60, 13, 13, 14])[0]
    mes = RND.randrange(1, 12 if anio == 2026 else 13)
    ini = date(anio, mes, RND.choice([1, 15]))
    frac = "ME" if ramo == "221" and RND.random() < 0.6 else RND.choices(["AN", "SE", "TR"], weights=[70, 15, 15])[0]
    prima = round(RND.uniform(pmin, pmax), 2)
    if ramo in ("2101", "231"):
        desc = f"{desc} {_matricula()}"
    extra = {}
    if RND.random() < 0.08:
        desde = max(add_months(ini, 3), DESDE)
        if desde < date(2026, 11, 1):
            dias = (date(2026, 11, 1) - desde).days
            anul = desde + timedelta(days=RND.randrange(0, dias))
            extra["anulada"] = date(anul.year, anul.month, 1)
            if extra["anulada"] <= ini:
                del extra["anulada"]
    num = f"{PREFIJO[cia]}-{ABREV[ramo]}-{7000 + _n_poliza}"
    POLIZAS.append((cia, num, ramo, tom, ini, frac, prima, desc, extra))
    GENERADAS.add(num)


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


def _azar(num, efecto):
    """Número en [0, 1) fijo para un recibo (no depende del orden de generación)."""
    h = hashlib.sha256(f"{num}|{efecto.isoformat()}".encode()).digest()
    return int.from_bytes(h[:4], "big") / 2**32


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
            elif num in GENERADAS and (azar := _azar(num, efecto)) < 0.045:
                # Pólizas generadas: devueltos (3 %), anulados y retenidos.
                sit, fsit = ("DE", efecto) if azar < 0.03 else ("AN", efecto) if azar < 0.04 else ("RE", add_months(efecto, 1))
            elif efecto < date(2026, 1, 1):
                sit, fsit = "LI", add_months(efecto, 1)
            else:
                sit, fsit = "CO", efecto
            out.append((efecto, fin, clase, sit, fsit, imp))
        efecto = fin
    if anulada and out:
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




# Siniestros y mensajes ----------------------------------------------------
# Para cada siniestro se generan:
#   - la declaración (V06, ClaseSiniestro DE): situación AP y reserva inicial;
#   - si tiene movimientos posteriores (pagos, cierre, rechazo o reapertura),
#     un segundo objeto con la historia completa (V07.1, ClaseSiniestro MO);
#   - si sigue vivo cuando V07.1 ya está en vigor (desde el 16/11/2026),
#     mensajes de tramitación V07.1 (proceso 601).
V071_DESDE = date(2026, 11, 16)
PROB_SINIESTRO = {"2101": 0.38, "231": 0.30, "281": 0.28, "282": 0.20, "221": 0.15, "291": 0.15, "2131": 0.12}
TIPOLOGIAS = {
    "2101": [("1308", "Colisión entre dos vehículos"), ("1313", "Rotura de luna"), ("1315", "Daños en aparcamiento")],
    "231": [("1313", "Rotura de luna"), ("1302", "Daños propios")],
    "281": [("1020", "Rotura de tubería de suministro"), ("1015", "Filtraciones internas"), ("1205", "Daños por granizo"),
            ("1101", "Asistencia de cerrajería")],
    "282": [("1607", "Incendio en la nave"), ("1409", "Sobretensión por tormenta")],
    "221": [("1511", "Reembolso de gastos médicos"), ("1501", "Asistencia sanitaria por accidente")],
    "291": [("1404", "Avería de maquinaria")],
    "2131": [("19", "Reclamación de responsabilidad civil de un tercero")],
}
MENSAJES = [
    ("RC", "RC-01", "Iniciada reclamación", "Reclamación iniciada ante la compañía contraria con el parte del asegurado."),
    ("VA", "VA-01", "Perito asignado", "Perito asignado al expediente; se pondrá en contacto con el asegurado."),
    ("VA", "VA-05", "Informe recibido", "Recibido el informe pericial; se revisa la valoración de los daños."),
    ("RP", "RP-08", "Reparador asignado", "Reparador asignado; cita pendiente de cerrar con el asegurado."),
    ("TI", "TI-07", "Solicitada documentación de cliente", "Se solicita al cliente la factura y las fotografías de los daños."),
    ("TI", "TI-12", "Nota del mediador", "El mediador confirma con el cliente la cuenta para el pago."),
    ("IN", "IN-01", "Pago indemnizatorio parcial", "Realizado un pago a cuenta de la indemnización."),
]


def _fecha_entre(a, b):
    return a + timedelta(days=RND.randrange(0, max(1, (b - a).days)))


def _siniestros():
    """Lista determinista de siniestros: dict con los datos de cada uno."""
    out = []
    for p in POLIZAS:
        cia, num, ramo, tom, ini, frac, prima, desc, extra = p
        if ramo not in PROB_SINIESTRO or "cert" in extra:
            continue
        fin = min(extra.get("anulada", HOY), HOY - timedelta(days=2))
        desde = max(ini, DESDE)
        if fin <= desde:
            continue
        for k in range(2):
            if RND.random() >= PROB_SINIESTRO[ramo] / (k + 1):
                break
            ocurr = _fecha_entre(desde, fin)
            decl = min(ocurr + timedelta(days=RND.randrange(0, 6)), HOY - timedelta(days=1))
            tip, texto = RND.choice(TIPOLOGIAS[ramo])
            reserva = round(RND.uniform(250, 4000 if ramo in ("2101", "281") else 9000), 2)
            situaciones = [("AP", decl)]
            pagos = []
            # Antigüedad: lo anterior a junio de 2026 está casi todo cerrado.
            if ocurr < date(2026, 6, 1):
                r = RND.random()
                if r < 0.80:
                    cierre = min(decl + timedelta(days=RND.randrange(30, 150)), HOY - timedelta(days=1))
                    situaciones.append(("CE", cierre))
                elif r < 0.92:
                    situaciones.append(("RC", min(decl + timedelta(days=RND.randrange(15, 60)), HOY - timedelta(days=1))))
            elif ocurr < date(2026, 11, 1):
                r = RND.random()
                if r < 0.45:
                    situaciones.append(("CE", min(decl + timedelta(days=RND.randrange(20, 90)), HOY - timedelta(days=1))))
                elif r < 0.55:
                    ce = min(decl + timedelta(days=RND.randrange(15, 40)), HOY - timedelta(days=20))
                    if ce > decl:
                        situaciones += [("CE", ce), ("RA", min(ce + timedelta(days=RND.randrange(5, 15)), HOY - timedelta(days=1)))]
            final = situaciones[-1][0]
            if final == "CE" or (final == "AP" and ocurr < date(2026, 11, 1) and RND.random() < 0.4):
                limite = situaciones[-1][1] if final == "CE" else HOY - timedelta(days=1)
                for orden in range(1, RND.randrange(2, 4)):
                    if limite <= decl:
                        break
                    pagos.append((orden, _fecha_entre(decl, limite), round(reserva * RND.uniform(0.15, 0.5), 2)))
                pagos.sort(key=lambda x: x[1])
                pagos = [(i, f, imp) for i, (_, f, imp) in enumerate(pagos, 1)]
            out.append({
                "cia": cia, "num": num, "ramo": ramo, "extra": extra, "desc": desc,
                "id": f"S-{num}-{k + 1:02d}", "ocurrencia": ocurr, "declaracion": decl,
                "tipologia": tip, "texto": texto, "reserva": reserva, "situaciones": situaciones, "pagos": pagos,
            })
    return out


SINIESTROS = _siniestros()


def _siniestro_xml(s, v071, completo):
    cia, num, ramo, extra = s["cia"], s["num"], s["ramo"], s["extra"]
    entidad = cia if v071 else f"<CodigoInterno>EA01</CodigoInterno><CodigoDGS>{cia}</CodigoDGS>"
    situaciones = s["situaciones"] if completo else s["situaciones"][:1]
    sit = "".join(f"<Situacion><SituacionSiniestro>{c}</SituacionSiniestro><FechaSituacion>{f(d)}</FechaSituacion></Situacion>"
                  for c, d in situaciones)
    cerrado = situaciones[-1][0] in ("CE", "RC")
    reserva = 0.0 if cerrado else s["reserva"]
    pagos = ""
    if completo and s["pagos"]:
        pagos = "<PagosSiniestro>" + "".join(
            f"<PagoSiniestro><NumeroOrden>{o}</NumeroOrden><FechaPago>{f(d)}</FechaPago><FechaLiquidacion>{f(d)}</FechaLiquidacion>"
            f"<ImportePago>{imp:.2f}</ImportePago></PagoSiniestro>" for o, d, imp in s["pagos"]) + "</PagosSiniestro>"
    return (f"<Siniestro><DatosPoliza><IdPoliza>{num}</IdPoliza>{MED}<CodigoEntidad>{entidad}</CodigoEntidad>"
            f"<DatosRamo><RamoDGS>{ramo}</RamoDGS><RamoEntidad>R{ramo}</RamoEntidad><DescripcionRamo>{RAMOS[ramo]}</DescripcionRamo></DatosRamo></DatosPoliza>"
            f"<DatosSiniestro><IdSiniestroEntidad>{s['id']}</IdSiniestroEntidad><FechaDeclaracion>{f(s['declaracion'])}</FechaDeclaracion>"
            f"<FechaOcurrencia>{f(s['ocurrencia'])}</FechaOcurrencia><PosicionSiniestro>RE</PosicionSiniestro>"
            f"<SituacionesSiniestro>{sit}</SituacionesSiniestro><DescripcionSiniestro>{escape(s['texto'])}</DescripcionSiniestro>"
            f"<TipologiaSiniestro>{s['tipologia']}</TipologiaSiniestro><Asegurado><IdRiesgo>R01</IdRiesgo></Asegurado>"
            f"<ImporteReserva>{reserva:.2f}</ImporteReserva>{pagos}{'<PorExpediente>false</PorExpediente>' if v071 else ''}"
            f"</DatosSiniestro></Siniestro>")


def con_movimientos(s):
    return len(s["situaciones"]) > 1 or bool(s["pagos"])


def mensajes(s):
    """Mensajes V07.1 de un siniestro vivo después del 16/11/2026."""
    ultimo = s["situaciones"][-1]
    if ultimo[0] in ("CE", "RC") and ultimo[1] < V071_DESDE:
        return []
    desde = max(s["declaracion"], V071_DESDE)
    hasta = HOY - timedelta(days=1)
    if hasta <= desde:
        return []
    out = []
    elegidos = RND.sample(MENSAJES, RND.randrange(1, 4))
    fechas = sorted(_fecha_entre(desde, hasta) for _ in elegidos)
    for i, ((amb, tit, tit_ent, texto), fch) in enumerate(zip(elegidos, fechas), 1):
        hora = f"{fch.isoformat()}T{9 + i:02d}:{RND.choice(['00', '15', '30', '45'])}:00"
        out.append(
            f"<Mensaje><DatosMensaje><Fecha>{hora}</Fecha><IdMensaje>M-{s['id'][2:]}-{i}</IdMensaje>"
            f"<Sistema>{'true' if amb == 'VA' else 'false'}</Sistema><Contenido>{escape(texto)}</Contenido>"
            f"<ExisteAdjunto>false</ExisteAdjunto></DatosMensaje><MensajeSiniestro><IdSiniestroEntidad>{s['id']}</IdSiniestroEntidad>"
            f"<Ambito>{amb}</Ambito><Titulo>{tit}</Titulo><TituloEntidad>{escape(tit_ent)}</TituloEntidad></MensajeSiniestro></Mensaje>")
    return out


def fichero(cia, clave, objetos, nombre_clase, version="6.0"):
    etiqueta = "V06" if version == "6.0" else "V07.1"
    return (f'<?xml version="1.0" encoding="UTF-8"?>\n<!-- Fichero EIAC {etiqueta} SINTÉTICO para el vault de ejemplo de CorreduCloud. Datos ficticios. -->\n'
            f'<ProcesosEIAC xmlns="http://www.tirea.es/EIAC/ProcesosEIAC">\n<Cabecera><FechaCreacion>{f(HOY)}</FechaCreacion>'
            f"<Emisor><CodigoInterno>EA01</CodigoInterno><CodigoDGS>{cia}</CodigoDGS></Emisor>"
            f"<Receptor><CodigoInterno>ME01</CodigoInterno><CodigoDGS>J9999</CodigoDGS></Receptor>"
            f"<DatosProcesos><DetalleProcesos><DetalleProceso><{nombre_clase}>{clave}</{nombre_clase}><Transaccion>OR</Transaccion><Periodo>TR</Periodo>"
            f"</DetalleProceso></DetalleProcesos></DatosProcesos><Version>{version}</Version></Cabecera>\n<Objetos>\n"
            + "\n".join(objetos) + "\n</Objetos>\n</ProcesosEIAC>\n")


def main():
    if len(sys.argv) != 2:
        sys.exit("uso: gen_eiac_ejemplo.py <directorio_salida>")
    out = Path(sys.argv[1])
    numeros = {p[1] for p in POLIZAS}
    assert set(RELACIONADOS) <= numeros, set(RELACIONADOS) - numeros
    out.mkdir(parents=True, exist_ok=True)
    total_p = total_r = total_s = total_m = 0
    for cia in sorted({p[0] for p in POLIZAS}):
        ps = [p for p in POLIZAS if p[0] == cia]
        rs = [r for p in ps for r in recibos(p)]
        (out / f"1_polizas_{cia}.xml").write_text(fichero(cia, "CA", [poliza_xml(p) for p in ps], "ClasePoliza"), encoding="utf-8")
        (out / f"2_recibos_{cia}.xml").write_text(fichero(cia, "MO", rs, "ClaseRecibo"), encoding="utf-8")
        total_p += len(ps)
        total_r += len(rs)
        ss = [s for s in SINIESTROS if s["cia"] == cia]
        if ss:
            (out / f"3_siniestros_{cia}.xml").write_text(
                fichero(cia, "DE", [_siniestro_xml(s, False, False) for s in ss], "ClaseSiniestro"), encoding="utf-8")
            movs = [_siniestro_xml(s, True, True) for s in ss if con_movimientos(s)]
            if movs:
                (out / f"4_siniestros_{cia}.xml").write_text(fichero(cia, "MO", movs, "ClaseSiniestro", "7.1"), encoding="utf-8")
            ms = [m for s in ss for m in mensajes(s)]
            if ms:
                (out / f"5_mensajes_{cia}.xml").write_text(fichero(cia, "MS", ms, "ClaseMensaje", "7.1"), encoding="utf-8")
            total_s += len(ss)
            total_m += len(ms)
    anios = {}
    for p in POLIZAS:
        for r in recibos(p):
            a = r[r.index("<FechaEfectoActual>") + 19:][:4]
            anios[a] = anios.get(a, 0) + 1
    abiertos = sum(1 for s in SINIESTROS if s["situaciones"][-1][0] in ("AP", "RA"))
    print(f"tomadores={len(CLIENTES)} pólizas={total_p} recibos={total_r} por_ejercicio={dict(sorted(anios.items()))} "
          f"siniestros={total_s} abiertos={abiertos} mensajes={total_m}")


if __name__ == "__main__":
    main()
