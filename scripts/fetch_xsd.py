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
rutas (nada fuera de xsd/<versión>/), y no sobrescribe un fichero distinto
salvo con XSD_SOBRESCRIBIR=1.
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
MAX_BYTES = 200 * 1024 * 1024  # una biblioteca EIAC ocupa unos pocos MB


def raiz():
    return os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "xsd")


def comprobar():
    """Informa de los XSD imprescindibles que faltan; devuelve 1 si falta alguno."""
    faltan = []
    for version, ficheros in VERSIONES.items():
        for f in ficheros:
            if not os.path.isfile(os.path.join(raiz(), version, f)):
                faltan.append(f"{version}/{f}")
    if not faltan:
        print("fetch-xsd: XSD oficiales presentes en xsd/v06 y xsd/v07_1")
        return 0
    print("fetch-xsd: faltan XSD oficiales:")
    for f in faltan:
        print(f"  xsd/{f}")
    print(
        "Descárgalos de la Biblioteca EIAC de CIMA (https://www.cimaseg.es/mundo-eiac/) e\n"
        "instálalos con: make fetch-xsd XSD_VERSION=v06|v07_1 XSD_URL=… (o XSD_FILE=…) XSD_SHA256=…"
    )
    return 1


def descargar(url, destino):
    partes = urllib.parse.urlparse(url)
    if partes.scheme != "https":
        raise SystemExit(f"fetch-xsd: solo se admiten URL https (no {partes.scheme or 'sin esquema'})")
    req = urllib.request.Request(url, headers={"User-Agent": "correducloud-fetch-xsd"})
    leidos = 0
    with urllib.request.urlopen(req, timeout=60) as resp, open(destino, "wb") as out:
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


def instalar(nombre, datos, dir_version, sobrescribir):
    nombre = os.path.basename(nombre.replace("\\", "/"))
    if not nombre or nombre.startswith(".") or not nombre.lower().endswith(EXTENSIONES):
        return False
    destino = os.path.join(dir_version, nombre)
    if os.path.exists(destino):
        with open(destino, "rb") as f:
            if f.read() == datos:
                print(f"  igual       {nombre}")
                return True
        if not sobrescribir:
            raise SystemExit(f"fetch-xsd: {destino} ya existe y es distinto (XSD_SOBRESCRIBIR=1 para sustituirlo)")
    fd, tmp = tempfile.mkstemp(dir=dir_version, prefix=".fetch-", suffix=".tmp")
    with os.fdopen(fd, "wb") as out:
        out.write(datos)
    os.chmod(tmp, 0o644)
    os.replace(tmp, destino)  # escritura atómica
    print(f"  instalado   {nombre}")
    return True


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

        dir_version = os.path.join(raiz(), version)
        os.makedirs(dir_version, exist_ok=True)
        instalados = 0
        if zipfile.is_zipfile(origen):
            with zipfile.ZipFile(origen) as z:
                for info in z.infolist():
                    if info.is_dir() or info.file_size > MAX_BYTES:
                        continue
                    if instalar(info.filename, z.read(info), dir_version, sobrescribir):
                        instalados += 1
        else:
            with open(origen, "rb") as f:
                nombre = os.path.basename(urllib.parse.urlparse(url).path) if url else os.path.basename(fichero)
                if instalar(nombre, f.read(), dir_version, sobrescribir):
                    instalados += 1
        if instalados == 0:
            raise SystemExit("fetch-xsd: el origen no contiene ficheros .xsd ni .xml")
        print(f"fetch-xsd: {instalados} ficheros en xsd/{version}")
    return comprobar()


if __name__ == "__main__":
    sys.exit(main())
