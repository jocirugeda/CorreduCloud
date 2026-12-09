-- Objetos EIAC completos (<Poliza>, <Recibo>, <Siniestro>, <Mensaje>) tal como
-- los envía la compañía, para volcar en las notas del vault todos sus bloques
-- y campos, también los que el modelo unificado no interpreta
-- (docs/obsidian-vault.md, "Datos EIAC").
--
-- * datos es el árbol de elementos (domain.NodoEIAC): {"n": nombre, "v": valor
--   de una hoja, "h": hijos en el orden del documento}.
-- * huella es el SHA-256 de datos: un objeto idéntico no se guarda dos veces
--   para el mismo agregado.
-- * Póliza y recibo publican el último objeto recibido (recibido_en): si
--   vuelve a llegar uno que ya estaba, pasa a ser el último. El siniestro
--   publica todos los suyos (siniestro y mensajes) por orden de llegada (id).
-- * agregado_id apunta a poliza, recibo o siniestro según agregado, como
--   documento.agregado_id y outbox.agregado_id.
BEGIN;

CREATE TABLE objeto_eiac (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    agregado    VARCHAR(10) NOT NULL,
    agregado_id UUID        NOT NULL,
    elemento    VARCHAR(20) NOT NULL,
    fichero_id  UUID        NOT NULL REFERENCES fichero_eiac (id) ON DELETE RESTRICT,
    huella      CHAR(64)    NOT NULL,
    datos       JSONB       NOT NULL,
    recibido_en TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT objeto_eiac_agregado_ck CHECK (agregado IN ('POLIZA', 'RECIBO', 'SINIESTRO')),
    CONSTRAINT objeto_eiac_elemento_ck CHECK (elemento IN ('Poliza', 'Recibo', 'Siniestro', 'Mensaje')),
    CONSTRAINT objeto_eiac_huella_ck CHECK (huella ~ '^[0-9a-f]{64}$'),
    CONSTRAINT objeto_eiac_uk UNIQUE (agregado, agregado_id, huella)
);

CREATE INDEX objeto_eiac_ultimo_idx ON objeto_eiac (agregado, agregado_id, recibido_en DESC, id DESC);
CREATE INDEX objeto_eiac_fichero_idx ON objeto_eiac (fichero_id);

COMMIT;
