BEGIN;

CREATE OR REPLACE FUNCTION set_actualizado_en() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        NEW.actualizado_en := clock_timestamp();
    ELSIF (to_jsonb(NEW) - 'actualizado_en' - 'vault_carpeta')
          IS DISTINCT FROM (to_jsonb(OLD) - 'actualizado_en' - 'vault_carpeta') THEN
        NEW.actualizado_en := clock_timestamp();
    END IF;
    RETURN NEW;
END;
$$;

DROP INDEX poliza_efecto_inicial_idx;
ALTER TABLE poliza
    DROP COLUMN nueva_produccion,
    DROP COLUMN fecha_primer_vencimiento,
    DROP COLUMN fecha_efecto_inicial;

COMMIT;
