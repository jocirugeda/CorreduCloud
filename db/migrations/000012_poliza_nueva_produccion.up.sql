-- Nueva producción y fecha de efecto inicial de la póliza.
--
-- fecha_efecto sigue siendo el efecto del periodo en curso (FechaEfectoActual);
-- fecha_efecto_inicial es el primer efecto del contrato (FechaEfectoInicial) y
-- fecha_primer_vencimiento, el fin del primer periodo cuando EIAC lo informa
-- porque no dura un año (FechaPrimerVencimiento).
--
-- nueva_produccion sigue la definición de EIAC para la clase NP: póliza en su
-- primer año de vida, hasta la primera renovación. Se calcula con las fechas
-- (no con now()), así que solo cambia cuando la compañía envía la renovación;
-- es la misma regla que domain.Poliza.NuevaProduccion.
BEGIN;

ALTER TABLE poliza
    ADD COLUMN fecha_efecto_inicial     DATE,
    ADD COLUMN fecha_primer_vencimiento DATE;

-- Las pólizas ya cargadas toman el efecto inicial del último movimiento
-- recibido (datos_origen guarda el XML normalizado); si no consta o es
-- incoherente, el efecto actual, como hace la ingesta.
UPDATE poliza p
SET fecha_efecto_inicial = COALESCE(
    (SELECT f.inicial
     FROM movimiento_poliza m
     CROSS JOIN LATERAL (
         SELECT substring(m.datos_origen -> 'fechas' ->> 'fechaEfectoInicial'
                          FROM '^\d{4}-\d{2}-\d{2}')::date AS inicial
     ) f
     WHERE m.poliza_id = p.id AND f.inicial <= p.fecha_efecto
     ORDER BY m.id DESC
     LIMIT 1),
    p.fecha_efecto);

ALTER TABLE poliza
    ALTER COLUMN fecha_efecto_inicial SET NOT NULL,
    ADD CONSTRAINT poliza_efecto_inicial_ck
        CHECK (fecha_efecto_inicial <= fecha_efecto),
    ADD CONSTRAINT poliza_primer_vencimiento_ck
        CHECK (fecha_primer_vencimiento IS NULL OR fecha_primer_vencimiento > fecha_efecto_inicial),
    ADD COLUMN nueva_produccion BOOLEAN NOT NULL GENERATED ALWAYS AS (
        fecha_efecto < COALESCE(fecha_primer_vencimiento,
                                (fecha_efecto_inicial + INTERVAL '1 year')::date)
    ) STORED;

-- Listados de nueva producción por año de alta.
CREATE INDEX poliza_efecto_inicial_idx ON poliza (fecha_efecto_inicial);

-- En un trigger BEFORE las columnas generadas aún no están calculadas: se
-- excluyen de la comparación (dependen de columnas que ya se comparan).
CREATE OR REPLACE FUNCTION set_actualizado_en() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        NEW.actualizado_en := clock_timestamp();
    ELSIF (to_jsonb(NEW) - 'actualizado_en' - 'vault_carpeta' - 'nueva_produccion')
          IS DISTINCT FROM (to_jsonb(OLD) - 'actualizado_en' - 'vault_carpeta' - 'nueva_produccion') THEN
        NEW.actualizado_en := clock_timestamp();
    END IF;
    RETURN NEW;
END;
$$;

COMMIT;
