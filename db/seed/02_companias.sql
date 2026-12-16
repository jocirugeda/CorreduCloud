-- Semilla de compañías (idempotente).
-- Fuente: xsd/aseguradoras_dgsfp.json, extracto del Registro administrativo de
-- entidades aseguradoras y reaseguradoras de la DGSFP (22 entidades).
-- codigo_dgs es la clave con la que el ingestor identifica a la compañía emisora
-- de un fichero EIAC; cif es el NIF de la entidad.

-- Corrección: versiones anteriores de esta semilla daban a ALLIANZ el código
-- C0010; el del registro es C0109. Se renombra la fila existente para conservar
-- sus referencias (pólizas, ficheros) en bases de datos ya sembradas.
UPDATE compania
   SET codigo_dgs = 'C0109'
 WHERE codigo_dgs = 'C0010'
   AND NOT EXISTS (SELECT 1 FROM compania WHERE codigo_dgs = 'C0109');

INSERT INTO compania (codigo_dgs, nombre, cif, activa, etiqueta) VALUES
    ('C0058', 'MAPFRE ESPAÑA',         'A28141935', true,  'compania/MAPFRE'),
    ('C0511', 'MAPFRE VIDA',           'A28229599', true,  'compania/MAPFRE_VIDA'),
    ('C0109', 'ALLIANZ',               'A28007748', true,  'compania/ALLIANZ'),
    ('C0723', 'AXA SEGUROS GENERALES', 'A60917978', true,  'compania/AXA'),
    ('C0724', 'AXA VIDA',              'A28235646', true,  'compania/AXA_VIDA'),
    ('C0072', 'GENERALI ESPAÑA',       'A28007268', true,  'compania/GENERALI'),
    ('E0189', 'ZURICH',                'W0072130H', true,  'compania/ZURICH'),
    ('C0039', 'ZURICH VIDA',           'A08168213', true,  'compania/ZURICH_VIDA'),
    ('C0468', 'OCCIDENT',              'A28119220', true,  'compania/OCCIDENT'),
    ('C0613', 'REALE SEGUROS',         'A78520293', true,  'compania/REALE_SEGUROS'),
    ('C0784', 'REALE VIDA',            'A84930791', true,  'compania/REALE_VIDA'),
    ('C0720', 'LÍNEA DIRECTA',         'A80871031', true,  'compania/LINEA_DIRECTA'),
    ('M0083', 'MUTUA MADRILEÑA',       'G28027118', true,  'compania/MUTUA_MADRILEÑA'),
    ('M0050', 'PELAYO',                'G28031623', true,  'compania/PELAYO'),
    ('C0031', 'CASER',                 'A28013050', true,  'compania/CASER'),
    ('C0174', 'SANTALUCÍA',            'A28039790', true,  'compania/SANTALUCIA'),
    ('C0133', 'OCASO',                 'A28016608', true,  'compania/OCASO'),
    ('C0124', 'SEGURCAIXA ADESLAS',    'A28011864', true,  'compania/SEGURCAIXA_ADESLAS'),
    ('C0320', 'SANITAS',               'A28037042', true,  'compania/SANITAS'),
    ('C0461', 'ASISA',                 'A08169294', true,  'compania/ASISA'),
    ('C0161', 'DKV SEGUROS',           'A50004209', true,  'compania/DKV_SEGUROS'),
    ('M0134', 'FIATC',                 'G08171407', true,  'compania/FIATC')
ON CONFLICT (codigo_dgs) DO UPDATE
    SET nombre      = EXCLUDED.nombre,
        cif         = EXCLUDED.cif,
        activa      = EXCLUDED.activa,
        etiqueta    = EXCLUDED.etiqueta;
