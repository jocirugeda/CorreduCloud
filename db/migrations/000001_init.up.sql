-- CC-05 · Esquema inicial del repositorio unificado CorreduCloud.
-- Modelo de datos: README.md, sección 3.
--
-- Convenciones:
--   * Enumerados como VARCHAR + CHECK (más fáciles de ampliar que los ENUM nativos).
--   * Todas las FK de negocio son ON DELETE RESTRICT: nunca se borran datos en cascada.
--     La única excepción es documento_etiqueta, que es un espejo de Nextcloud.
--   * Importes en NUMERIC(12,2).
--   * gen_random_uuid() es nativo desde PostgreSQL 13.

BEGIN;

-- ---------------------------------------------------------------------------
-- Funciones comunes
-- ---------------------------------------------------------------------------

-- Actualiza actualizado_en solo cuando la fila cambia de verdad, de modo que
-- un upsert con los mismos datos (reingesta de un fichero) no altere la marca.
CREATE FUNCTION set_actualizado_en() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        NEW.actualizado_en := clock_timestamp();
    ELSIF ROW(NEW.*) IS DISTINCT FROM ROW(OLD.*) THEN
        NEW.actualizado_en := clock_timestamp();
    END IF;
    RETURN NEW;
END;
$$;

-- ---------------------------------------------------------------------------
-- Catálogos
-- ---------------------------------------------------------------------------

CREATE TABLE compania (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    codigo_dgs      VARCHAR(10)  NOT NULL,
    nombre          VARCHAR(200) NOT NULL,
    cif             VARCHAR(9),
    activa          BOOLEAN      NOT NULL DEFAULT true,
    etiqueta_nc     VARCHAR(100) NOT NULL,
    creado_en       TIMESTAMPTZ  NOT NULL DEFAULT now(),
    actualizado_en  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT compania_codigo_dgs_uk UNIQUE (codigo_dgs),
    CONSTRAINT compania_cif_uk UNIQUE (cif)
);

CREATE TABLE ramo (
    id           SMALLINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    codigo       VARCHAR(10)  NOT NULL,
    nombre       VARCHAR(100) NOT NULL,
    datos_salud  BOOLEAN      NOT NULL DEFAULT false,
    CONSTRAINT ramo_codigo_uk UNIQUE (codigo)
);

CREATE TABLE etiqueta (
    id         INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    nombre     VARCHAR(100) NOT NULL,
    categoria  VARCHAR(20)  NOT NULL,
    nc_tag_id  INT,
    CONSTRAINT etiqueta_nombre_uk UNIQUE (nombre),
    CONSTRAINT etiqueta_nc_tag_id_uk UNIQUE (nc_tag_id),
    CONSTRAINT etiqueta_categoria_ck
        CHECK (categoria IN ('COMPANIA', 'RAMO', 'ESTADO', 'ANIO', 'TIPO_DOC'))
);

-- ---------------------------------------------------------------------------
-- Ingesta EIAC
-- ---------------------------------------------------------------------------

CREATE TABLE fichero_eiac (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    nombre_original  VARCHAR(255) NOT NULL,
    sha256           CHAR(64)     NOT NULL,
    version_eiac     VARCHAR(5)   NOT NULL,
    tipo_mensaje     VARCHAR(20),
    compania_id      UUID REFERENCES compania (id) ON DELETE RESTRICT,
    estado           VARCHAR(20)  NOT NULL DEFAULT 'RECIBIDO',
    registros_total  INT,
    registros_ok     INT,
    recibido_en      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    procesado_en     TIMESTAMPTZ,
    CONSTRAINT fichero_eiac_sha256_uk UNIQUE (sha256),
    CONSTRAINT fichero_eiac_sha256_ck CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    CONSTRAINT fichero_eiac_version_ck CHECK (version_eiac IN ('V06', 'V07.1')),
    CONSTRAINT fichero_eiac_tipo_mensaje_ck
        CHECK (tipo_mensaje IN ('POLIZA', 'RECIBO', 'SINIESTRO', 'LIQUIDACION')),
    CONSTRAINT fichero_eiac_estado_ck
        CHECK (estado IN ('RECIBIDO', 'VALIDADO', 'PROCESADO', 'CON_AVISOS', 'RECHAZADO')),
    CONSTRAINT fichero_eiac_registros_ck
        CHECK (registros_ok IS NULL OR registros_total IS NULL OR registros_ok <= registros_total)
);

CREATE INDEX fichero_eiac_estado_idx ON fichero_eiac (estado, recibido_en DESC);
CREATE INDEX fichero_eiac_compania_idx ON fichero_eiac (compania_id);

CREATE TABLE incidencia_ingesta (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    fichero_id  UUID         NOT NULL REFERENCES fichero_eiac (id) ON DELETE RESTRICT,
    severidad   VARCHAR(5)   NOT NULL,
    codigo      VARCHAR(50)  NOT NULL,
    mensaje     TEXT         NOT NULL,
    xpath       VARCHAR(500),
    CONSTRAINT incidencia_ingesta_severidad_ck CHECK (severidad IN ('ERROR', 'AVISO'))
);

CREATE INDEX incidencia_ingesta_fichero_idx ON incidencia_ingesta (fichero_id);

-- ---------------------------------------------------------------------------
-- Clientes
-- ---------------------------------------------------------------------------

CREATE TABLE cliente (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tipo_documento    VARCHAR(3)   NOT NULL,
    documento         VARCHAR(20)  NOT NULL,
    tipo_persona      CHAR(1)      NOT NULL,
    nombre            VARCHAR(200) NOT NULL,
    apellido1         VARCHAR(100),
    apellido2         VARCHAR(100),
    fecha_nacimiento  DATE,
    nc_carpeta_path   VARCHAR(500),
    nc_contacto_uid   VARCHAR(255),
    fusionado_en      UUID REFERENCES cliente (id) ON DELETE RESTRICT,
    creado_en         TIMESTAMPTZ  NOT NULL DEFAULT now(),
    actualizado_en    TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT cliente_documento_uk UNIQUE (documento),
    CONSTRAINT cliente_nc_carpeta_path_uk UNIQUE (nc_carpeta_path),
    CONSTRAINT cliente_nc_contacto_uid_uk UNIQUE (nc_contacto_uid),
    CONSTRAINT cliente_tipo_documento_ck CHECK (tipo_documento IN ('NIF', 'NIE', 'CIF', 'PAS')),
    -- Documento normalizado: mayúsculas, sin espacios ni guiones.
    CONSTRAINT cliente_documento_ck CHECK (documento ~ '^[0-9A-Z]+$'),
    CONSTRAINT cliente_tipo_persona_ck CHECK (tipo_persona IN ('F', 'J')),
    CONSTRAINT cliente_fusionado_en_ck CHECK (fusionado_en IS NULL OR fusionado_en <> id)
);

CREATE INDEX cliente_fusionado_en_idx ON cliente (fusionado_en) WHERE fusionado_en IS NOT NULL;
CREATE INDEX cliente_nombre_fts_idx ON cliente USING gin (
    to_tsvector('spanish',
        nombre || ' ' || coalesce(apellido1, '') || ' ' || coalesce(apellido2, ''))
);

CREATE TABLE contacto_cliente (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    cliente_id         UUID        NOT NULL REFERENCES cliente (id) ON DELETE RESTRICT,
    tipo               VARCHAR(10) NOT NULL,
    valor              TEXT        NOT NULL,
    principal          BOOLEAN     NOT NULL DEFAULT false,
    origen_fichero_id  UUID REFERENCES fichero_eiac (id) ON DELETE RESTRICT,
    CONSTRAINT contacto_cliente_uk UNIQUE (cliente_id, tipo, valor),
    CONSTRAINT contacto_cliente_tipo_ck CHECK (tipo IN ('EMAIL', 'TEL', 'MOVIL', 'DIRECCION'))
);

-- Como mucho un contacto principal por cliente y tipo.
CREATE UNIQUE INDEX contacto_cliente_principal_uk
    ON contacto_cliente (cliente_id, tipo) WHERE principal;
CREATE INDEX contacto_cliente_origen_idx ON contacto_cliente (origen_fichero_id);

CREATE TABLE comunicacion (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    cliente_id     UUID        NOT NULL REFERENCES cliente (id) ON DELETE RESTRICT,
    canal          VARCHAR(10) NOT NULL,
    sentido        VARCHAR(10) NOT NULL,
    asunto         VARCHAR(255),
    resumen        TEXT,
    nc_referencia  VARCHAR(500),
    fecha          TIMESTAMPTZ NOT NULL,
    CONSTRAINT comunicacion_canal_ck CHECK (canal IN ('EMAIL', 'TELEFONO', 'TALK', 'CARTA')),
    CONSTRAINT comunicacion_sentido_ck CHECK (sentido IN ('ENTRANTE', 'SALIENTE'))
);

CREATE INDEX comunicacion_cliente_fecha_idx ON comunicacion (cliente_id, fecha DESC);

-- ---------------------------------------------------------------------------
-- Pólizas
-- ---------------------------------------------------------------------------

CREATE TABLE poliza (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    compania_id         UUID          NOT NULL REFERENCES compania (id) ON DELETE RESTRICT,
    ramo_id             SMALLINT      NOT NULL REFERENCES ramo (id) ON DELETE RESTRICT,
    numero_poliza       VARCHAR(50)   NOT NULL,
    estado              VARCHAR(15)   NOT NULL,
    fecha_efecto        DATE          NOT NULL,
    fecha_vencimiento   DATE,
    forma_pago          VARCHAR(15),
    prima_total         NUMERIC(12,2),
    producto            VARCHAR(200),
    descripcion_riesgo  TEXT,
    nc_carpeta_path     VARCHAR(500),
    creado_en           TIMESTAMPTZ   NOT NULL DEFAULT now(),
    actualizado_en      TIMESTAMPTZ   NOT NULL DEFAULT now(),
    CONSTRAINT poliza_compania_numero_uk UNIQUE (compania_id, numero_poliza),
    CONSTRAINT poliza_nc_carpeta_path_uk UNIQUE (nc_carpeta_path),
    CONSTRAINT poliza_estado_ck
        CHECK (estado IN ('VIGENTE', 'ANULADA', 'SUSPENDIDA', 'VENCIDA')),
    CONSTRAINT poliza_forma_pago_ck
        CHECK (forma_pago IN ('ANUAL', 'SEMESTRAL', 'TRIMESTRAL', 'MENSUAL', 'UNICA')),
    CONSTRAINT poliza_fechas_ck
        CHECK (fecha_vencimiento IS NULL OR fecha_vencimiento >= fecha_efecto)
);

CREATE INDEX poliza_ramo_idx ON poliza (ramo_id);
-- Calendario de vencimientos: solo pólizas vigentes.
CREATE INDEX poliza_vencimiento_vigente_idx
    ON poliza (fecha_vencimiento) WHERE estado = 'VIGENTE';

CREATE TABLE poliza_interviniente (
    poliza_id   UUID        NOT NULL REFERENCES poliza (id) ON DELETE RESTRICT,
    cliente_id  UUID        NOT NULL REFERENCES cliente (id) ON DELETE RESTRICT,
    rol         VARCHAR(12) NOT NULL,
    PRIMARY KEY (poliza_id, cliente_id, rol),
    CONSTRAINT poliza_interviniente_rol_ck
        CHECK (rol IN ('TOMADOR', 'ASEGURADO', 'BENEFICIARIO', 'CONDUCTOR'))
);

-- Ficha del cliente: pólizas en las que participa con cualquier rol.
CREATE INDEX poliza_interviniente_cliente_idx ON poliza_interviniente (cliente_id);

CREATE TABLE movimiento_poliza (
    id                BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    poliza_id         UUID        NOT NULL REFERENCES poliza (id) ON DELETE RESTRICT,
    fichero_id        UUID        NOT NULL REFERENCES fichero_eiac (id) ON DELETE RESTRICT,
    tipo              VARCHAR(20) NOT NULL,
    fecha_movimiento  DATE        NOT NULL,
    datos_origen      JSONB,
    CONSTRAINT movimiento_poliza_tipo_ck CHECK (tipo IN
        ('NUEVA_PRODUCCION', 'SUPLEMENTO', 'ANULACION', 'CARTERA', 'REHABILITACION'))
);

CREATE INDEX movimiento_poliza_poliza_idx ON movimiento_poliza (poliza_id, fecha_movimiento);
CREATE INDEX movimiento_poliza_fichero_idx ON movimiento_poliza (fichero_id);

-- ---------------------------------------------------------------------------
-- Recibos
-- ---------------------------------------------------------------------------

CREATE TABLE recibo (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    poliza_id          UUID          NOT NULL REFERENCES poliza (id) ON DELETE RESTRICT,
    numero_recibo      VARCHAR(50)   NOT NULL,
    tipo               VARCHAR(20),
    estado             VARCHAR(10)   NOT NULL,
    fecha_efecto       DATE          NOT NULL,
    fecha_vencimiento  DATE,
    prima_neta         NUMERIC(12,2),
    impuestos          NUMERIC(12,2),
    prima_total        NUMERIC(12,2) NOT NULL,
    comision           NUMERIC(12,2),
    nc_evento_uid      VARCHAR(255),
    fichero_id         UUID REFERENCES fichero_eiac (id) ON DELETE RESTRICT,
    creado_en          TIMESTAMPTZ   NOT NULL DEFAULT now(),
    actualizado_en     TIMESTAMPTZ   NOT NULL DEFAULT now(),
    CONSTRAINT recibo_poliza_numero_uk UNIQUE (poliza_id, numero_recibo),
    CONSTRAINT recibo_tipo_ck
        CHECK (tipo IN ('NUEVA_PRODUCCION', 'CARTERA', 'SUPLEMENTO', 'EXTORNO')),
    CONSTRAINT recibo_estado_ck
        CHECK (estado IN ('PENDIENTE', 'COBRADO', 'DEVUELTO', 'ANULADO')),
    CONSTRAINT recibo_prima_total_ck CHECK (prima_total >= 0 OR tipo = 'EXTORNO')
);

CREATE INDEX recibo_estado_vencimiento_idx ON recibo (estado, fecha_vencimiento);
CREATE INDEX recibo_fichero_idx ON recibo (fichero_id);

-- ---------------------------------------------------------------------------
-- Siniestros
-- ---------------------------------------------------------------------------

CREATE TABLE siniestro (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    poliza_id         UUID          NOT NULL REFERENCES poliza (id) ON DELETE RESTRICT,
    numero_siniestro  VARCHAR(50)   NOT NULL,
    fecha_ocurrencia  DATE          NOT NULL,
    fecha_apertura    DATE,
    fecha_cierre      DATE,
    estado            VARCHAR(12)   NOT NULL,
    descripcion       TEXT,
    importe_reserva   NUMERIC(12,2),
    importe_pagado    NUMERIC(12,2),
    nc_carpeta_path   VARCHAR(500),
    creado_en         TIMESTAMPTZ   NOT NULL DEFAULT now(),
    actualizado_en    TIMESTAMPTZ   NOT NULL DEFAULT now(),
    CONSTRAINT siniestro_poliza_numero_uk UNIQUE (poliza_id, numero_siniestro),
    CONSTRAINT siniestro_nc_carpeta_path_uk UNIQUE (nc_carpeta_path),
    CONSTRAINT siniestro_estado_ck
        CHECK (estado IN ('ABIERTO', 'EN_TRAMITE', 'CERRADO', 'RECHAZADO')),
    CONSTRAINT siniestro_fechas_ck
        CHECK (fecha_cierre IS NULL OR fecha_cierre >= fecha_ocurrencia)
);

CREATE INDEX siniestro_estado_idx ON siniestro (estado);

CREATE TABLE nota_siniestro (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    siniestro_id  UUID        NOT NULL REFERENCES siniestro (id) ON DELETE RESTRICT,
    fecha         TIMESTAMPTZ NOT NULL,
    texto         TEXT        NOT NULL,
    origen        VARCHAR(10) NOT NULL DEFAULT 'EIAC',
    CONSTRAINT nota_siniestro_origen_ck CHECK (origen IN ('EIAC', 'USUARIO'))
);

CREATE INDEX nota_siniestro_siniestro_idx ON nota_siniestro (siniestro_id, fecha);

-- ---------------------------------------------------------------------------
-- Documentos y etiquetas (espejo de Nextcloud)
-- ---------------------------------------------------------------------------

CREATE TABLE documento (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    cliente_id    UUID REFERENCES cliente (id) ON DELETE RESTRICT,
    poliza_id     UUID REFERENCES poliza (id) ON DELETE RESTRICT,
    siniestro_id  UUID REFERENCES siniestro (id) ON DELETE RESTRICT,
    tipo          VARCHAR(15)  NOT NULL,
    nc_file_id    VARCHAR(50),
    nc_path       VARCHAR(1000) NOT NULL,
    sha256        CHAR(64),
    generado      BOOLEAN      NOT NULL,
    creado_en     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT documento_nc_file_id_uk UNIQUE (nc_file_id),
    CONSTRAINT documento_tipo_ck CHECK (tipo IN
        ('FICHA', 'CONDICIONADO', 'RECIBO', 'PARTE', 'IDENTIFICACION', 'OTRO')),
    CONSTRAINT documento_vinculo_ck
        CHECK (num_nonnulls(cliente_id, poliza_id, siniestro_id) >= 1)
);

CREATE INDEX documento_cliente_idx ON documento (cliente_id) WHERE cliente_id IS NOT NULL;
CREATE INDEX documento_poliza_idx ON documento (poliza_id) WHERE poliza_id IS NOT NULL;
CREATE INDEX documento_siniestro_idx ON documento (siniestro_id) WHERE siniestro_id IS NOT NULL;

CREATE TABLE documento_etiqueta (
    documento_id  UUID NOT NULL REFERENCES documento (id) ON DELETE CASCADE,
    etiqueta_id   INT  NOT NULL REFERENCES etiqueta (id) ON DELETE CASCADE,
    PRIMARY KEY (documento_id, etiqueta_id)
);

CREATE INDEX documento_etiqueta_etiqueta_idx ON documento_etiqueta (etiqueta_id);

-- ---------------------------------------------------------------------------
-- Outbox de publicación hacia Nextcloud
-- ---------------------------------------------------------------------------

CREATE TABLE outbox (
    id                    BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    agregado              VARCHAR(10) NOT NULL,
    agregado_id           UUID        NOT NULL, -- referencia polimórfica, sin FK
    evento                VARCHAR(10) NOT NULL,
    intentos              INT         NOT NULL DEFAULT 0,
    creado_en             TIMESTAMPTZ NOT NULL DEFAULT now(),
    siguiente_intento_en  TIMESTAMPTZ NOT NULL DEFAULT now(),
    publicado_en          TIMESTAMPTZ,
    ultimo_error          TEXT,
    CONSTRAINT outbox_agregado_ck
        CHECK (agregado IN ('CLIENTE', 'POLIZA', 'RECIBO', 'SINIESTRO')),
    CONSTRAINT outbox_evento_ck CHECK (evento IN ('UPSERT', 'DELETE')),
    CONSTRAINT outbox_intentos_ck CHECK (intentos >= 0)
);

-- Cola pendiente que consume el worker (FOR UPDATE SKIP LOCKED).
CREATE INDEX outbox_pendiente_idx
    ON outbox (siguiente_intento_en, id) WHERE publicado_en IS NULL;

-- ---------------------------------------------------------------------------
-- Triggers de actualizado_en
-- ---------------------------------------------------------------------------

CREATE TRIGGER compania_set_actualizado_en BEFORE INSERT OR UPDATE ON compania
    FOR EACH ROW EXECUTE FUNCTION set_actualizado_en();
CREATE TRIGGER cliente_set_actualizado_en BEFORE INSERT OR UPDATE ON cliente
    FOR EACH ROW EXECUTE FUNCTION set_actualizado_en();
CREATE TRIGGER poliza_set_actualizado_en BEFORE INSERT OR UPDATE ON poliza
    FOR EACH ROW EXECUTE FUNCTION set_actualizado_en();
CREATE TRIGGER recibo_set_actualizado_en BEFORE INSERT OR UPDATE ON recibo
    FOR EACH ROW EXECUTE FUNCTION set_actualizado_en();
CREATE TRIGGER siniestro_set_actualizado_en BEFORE INSERT OR UPDATE ON siniestro
    FOR EACH ROW EXECUTE FUNCTION set_actualizado_en();

COMMIT;
