#!/usr/bin/env python3
"""Obtiene los XSD (y ejemplos) oficiales EIAC en xsd/<versión>/ (make fetch-xsd).

Los XSD de la Biblioteca EIAC de CIMA (https://www.cimaseg.es/mundo-eiac/) no
se redistribuyen en el repositorio. Este script los instala de forma
reproducible desde una URL que elige quien lo ejecuta (un .zip de la
biblioteca o un .xsd/.xml suelto) o desde un fichero ya descargado, y
comprueba su SHA-256:

  make fetch-xsd XSD_VERSION=v07_1 XSD_URL=https://… XSD_SHA256=<sha256>
  make fetch-xsd XSD_VERSION=v06   XSD_FILE=~/Descargas/EIAC_V06.zip XSD_SHA256=<sha256>
  make fetch-xsd                   # solo comprueba qué falta

Sin XSD_SHA256 no instala nada (salvo XSD_INSEGURO=1, que solo muestra la
suma para fijarla). De un .zip extrae únicamente los .xsd y .xml, sin sus
rutas (nada fuera de xsd/<versión>/), con límites de tamaño y de entradas;
comprueba todos los conflictos antes de escribir y no sobrescribe un fichero
distinto salvo con XSD_SOBRESCRIBIR=1. Termina con 0 si la versión pedida
queda completa.
"""

import hashlib
import os
import sys
import tempfile
import urllib.parse
import urllib.request
import zipfile

VERSIONES = {
    # versión → patrones de los ficheros imprescindibles para validar.
    "v06": ("ProcesosEIAC_V06.xsd", "TiposEIAC_V06.xsd"),
    "v07_1": ("ProcesosEIAC-V07-1_V06.xsd", "TiposEIAC-V07-1_V06.xsd"),
}
EXTENSIONES = (".xsd", ".xml")
MAX_BYTES = 200 * 1024 * 1024  # descarga o fichero; una biblioteca EIAC ocupa pocos MB
MAX_TOTAL = 200 * 1024 * 1024  # suma de lo extraído de un .zip (zip bomb)
MAX_ENTRADAS = 1000


def raiz():
    return os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "xsd")


def faltan_de(version):
    return [f for f in VERSIONES[version] if not os.path.isfile(os.path.join(raiz(), version, f))]


def comprobar(versiones=None):
    """Informa de los XSD imprescindibles que faltan; devuelve 1 si falta alguno de versiones."""
    versiones = versiones or list(VERSIONES)
    faltan = [f"{v}/{f}" for v in versiones for f in faltan_de(v)]
    if not faltan:
        print(f"fetch-xsd: XSD oficiales presentes en {', '.join('xsd/' + v for v in versiones)}")
        return 0
    print("fetch-xsd: faltan XSD oficiales:")
    for f in faltan:
        print(f"  xsd/{f}")
    print(
        "Descárgalos de la Biblioteca EIAC de CIMA (https://www.cimaseg.es/mundo-eiac/) e\n"
        "instálalos con: make fetch-xsd XSD_VERSION=v06|v07_1 XSD_URL=… (o XSD_FILE=…) XSD_SHA256=…"
    )
    return 1


class SoloHTTPS(urllib.request.HTTPRedirectHandler):
    """No sigue una redirección que salga de https."""

    def redirect_request(self, req, fp, code, msg, headers, newurl):
        if urllib.parse.urlparse(newurl).scheme != "https":
            raise SystemExit(f"fetch-xsd: redirección a una URL que no es https ({newurl}); no se descarga")
        return super().redirect_request(req, fp, code, msg, headers, newurl)


def descargar(url, destino):
    req = urllib.request.Request(url, headers={"User-Agent": "correducloud-fetch-xsd"})
    abridor = urllib.request.build_opener(SoloHTTPS)
    leidos = 0
    with abridor.open(req, timeout=60) as resp, open(destino, "wb") as out:
        while True:
            bloque = resp.read(1 << 16)
            if not bloque:
                break
            leidos += len(bloque)
            if leidos > MAX_BYTES:
                raise SystemExit(f"fetch-xsd: la descarga supera {MAX_BYTES // (1024 * 1024)} MB")
            out.write(bloque)


def sha256(ruta):
    h = hashlib.sha256()
    with open(ruta, "rb") as f:
        for bloque in iter(lambda: f.read(1 << 16), b""):
            h.update(bloque)
    return h.hexdigest()


def nombre_valido(nombre):
    """Nombre sin ruta, o None si no es un .xsd/.xml instalable."""
    nombre = os.path.basename(nombre.replace("\\", "/"))
    if not nombre or nombre.startswith(".") or not nombre.lower().endswith(EXTENSIONES):
        return None
    return nombre


def leer_zip(origen):
    """Lee en memoria los .xsd/.xml del zip, sin fiarse de los tamaños declarados."""
    ficheros, total = {}, 0
    with zipfile.ZipFile(origen) as z:
        entradas = z.infolist()
        if len(entradas) > MAX_ENTRADAS:
            raise SystemExit(f"fetch-xsd: el zip tiene más de {MAX_ENTRADAS} entradas")
        for info in entradas:
            nombre = None if info.is_dir() else nombre_valido(info.filename)
            if nombre is None:
                continue
            if nombre in ficheros:
                raise SystemExit(f"fetch-xsd: el zip trae dos ficheros {nombre} en carpetas distintas; no se instala nada")
            with z.open(info) as f:
                datos = f.read(MAX_TOTAL - total + 1)
            total += len(datos)
            if total > MAX_TOTAL:
                raise SystemExit(f"fetch-xsd: el contenido del zip supera {MAX_TOTAL // (1024 * 1024)} MB")
            ficheros[nombre] = datos
    return ficheros


def comprobar_version(version, ficheros):
    """Rechaza un origen que trae los XSD de otra versión y ninguno de la pedida."""
    propios = set(VERSIONES[version]) & set(ficheros)
    ajenos = {f for v, fs in VERSIONES.items() if v != version for f in fs} & set(ficheros)
    if ajenos and not propios:
        raise SystemExit(f"fetch-xsd: el origen trae {', '.join(sorted(ajenos))}, que no son de {version}")


def instalar(ficheros, dir_version, sobrescribir):
    """Comprueba todos los conflictos antes de escribir nada; cada escritura es atómica."""
    nuevos = {}
    for nombre, datos in sorted(ficheros.items()):
        destino = os.path.join(dir_version, nombre)
        if os.path.exists(destino):
            with open(destino, "rb") as f:
                if f.read() == datos:
                    print(f"  igual       {nombre}")
                    continue
            if not sobrescribir:
                raise SystemExit(f"fetch-xsd: {destino} ya existe y es distinto (XSD_SOBRESCRIBIR=1 para sustituirlo); no se instala nada")
        nuevos[nombre] = datos
    for nombre, datos in nuevos.items():
        fd, tmp = tempfile.mkstemp(dir=dir_version, prefix=".fetch-", suffix=".tmp")
        try:
            with os.fdopen(fd, "wb") as out:
                out.write(datos)
            os.chmod(tmp, 0o644)
            os.replace(tmp, os.path.join(dir_version, nombre))
        finally:
            if os.path.exists(tmp):
                os.unlink(tmp)
        print(f"  instalado   {nombre}")


def main():
    version = os.environ.get("XSD_VERSION", "").strip()
    url = os.environ.get("XSD_URL", "").strip()
    fichero = os.path.expanduser(os.environ.get("XSD_FILE", "").strip())
    esperado = os.environ.get("XSD_SHA256", "").strip().lower()
    inseguro = os.environ.get("XSD_INSEGURO", "") == "1"
    sobrescribir = os.environ.get("XSD_SOBRESCRIBIR", "") == "1"

    if not url and not fichero:
        return comprobar()
    if url and fichero:
        raise SystemExit("fetch-xsd: indica XSD_URL o XSD_FILE, no los dos")
    if version not in VERSIONES:
        raise SystemExit(f"fetch-xsd: XSD_VERSION debe ser {' o '.join(VERSIONES)}")
    if url and urllib.parse.urlparse(url).scheme != "https":
        raise SystemExit("fetch-xsd: solo se admiten URL https")
    if fichero and (not os.path.isfile(fichero) or os.path.getsize(fichero) > MAX_BYTES):
        raise SystemExit(f"fetch-xsd: {fichero} no es un fichero o supera {MAX_BYTES // (1024 * 1024)} MB")
    if not esperado and not inseguro:
        raise SystemExit("fetch-xsd: falta XSD_SHA256 (XSD_INSEGURO=1 solo calcula la suma y no instala)")

    with tempfile.TemporaryDirectory(prefix="correducloud-xsd-") as tmp:
        origen = fichero
        if url:
            nombre = os.path.basename(urllib.parse.urlparse(url).path) or "descarga"
            origen = os.path.join(tmp, nombre)
            print(f"fetch-xsd: descargando {url}")
            descargar(url, origen)
        suma = sha256(origen)
        print(f"fetch-xsd: SHA-256 {suma}")
        if not esperado:
            print("fetch-xsd: XSD_INSEGURO=1: no se instala; fija XSD_SHA256 con esta suma tras verificar el origen")
            return 0
        if suma != esperado:
            raise SystemExit(f"fetch-xsd: SHA-256 distinto del esperado ({esperado}); no se instala nada")

        if zipfile.is_zipfile(origen):
            ficheros = leer_zip(origen)
        else:
            nombre = nombre_valido(os.path.basename(urllib.parse.urlparse(url).path) if url else fichero)
            with open(origen, "rb") as f:
                ficheros = {nombre: f.read()} if nombre else {}
        if not ficheros:
            raise SystemExit("fetch-xsd: el origen no contiene ficheros .xsd ni .xml")
        comprobar_version(version, ficheros)

        dir_version = os.path.join(raiz(), version)
        os.makedirs(dir_version, exist_ok=True)
        instalar(ficheros, dir_version, sobrescribir)
        print(f"fetch-xsd: {len(ficheros)} ficheros en xsd/{version}")
    # Éxito si la versión pedida queda completa; de las demás, solo se informa.
    resultado = comprobar([version])
    otras = [v for v in VERSIONES if v != version and faltan_de(v)]
    if otras:
        print(f"fetch-xsd: aviso: también faltan los XSD de {', '.join(otras)}")
    return resultado


if __name__ == "__main__":
    sys.exit(main())
