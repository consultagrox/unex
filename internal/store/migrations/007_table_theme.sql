-- 007_table_theme.sql: diseno de la mesa elegido por el anfitrion (v11).
--
-- table_theme: pano (verde, por defecto), aurora, nebulosa o eclipse. Se
-- puede cambiar en cualquier momento, tambien durante la partida.
ALTER TABLE rooms ADD COLUMN table_theme TEXT NOT NULL DEFAULT 'pano'
    CHECK (table_theme IN ('pano', 'aurora', 'nebulosa', 'eclipse'));
