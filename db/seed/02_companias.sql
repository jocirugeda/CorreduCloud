-- Semilla de compañías iniciales (idempotente).
-- PROVISIONAL: verificar cada codigo_dgs contra el Registro administrativo de
-- entidades aseguradoras de la DGSFP antes de usar ficheros EIAC reales, porque es
-- la clave con la que el ingestor identifica a la compañía emisora.
INSERT INTO compania (codigo_dgs, nombre, etiqueta_nc) VALUES
    ('C0058', 'MAPFRE ESPAÑA',     'compañia:MAPFRE'),
    ('C0010', 'ALLIANZ',           'compañia:ALLIANZ'),
    ('C0723', 'AXA SEGUROS',       'compañia:AXA'),
    ('C0072', 'GENERALI ESPAÑA',   'compañia:GENERALI'),
    ('M0083', 'MUTUA MADRILEÑA',   'compañia:MUTUA_MADRILEÑA')
ON CONFLICT (codigo_dgs) DO UPDATE
    SET nombre = EXCLUDED.nombre,
        etiqueta_nc = EXCLUDED.etiqueta_nc;
