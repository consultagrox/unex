-- 002_modes_clock.sql: modos de juego, configuracion de sala y reloj de partida.
--
-- Se usa ALTER TABLE ... ADD COLUMN (sin reconstruir tablas): SQLite lo admite
-- en tablas STRICT siempre que la columna tenga tipo declarado, y permite
-- CHECK y DEFAULT constante. Con NOT NULL el DEFAULT no puede ser NULL.
-- Los CHECK se validan contra las filas existentes (SQLite >= 3.37), y los
-- DEFAULT elegidos los cumplen, asi que una BD de la v1 migra sin perder datos.
-- Al no reconstruir tablas no hace falta tocar PRAGMA foreign_keys (que no
-- puede cambiarse dentro de la transaccion de la migracion).

-- Configuracion de sala elegida por el host.
ALTER TABLE rooms ADD COLUMN game_mode TEXT NOT NULL DEFAULT 'no_mercy'
    CHECK (game_mode IN ('classic', 'no_mercy'));
ALTER TABLE rooms ADD COLUMN match_timer_minutes INTEGER NOT NULL DEFAULT 15
    CHECK (match_timer_minutes IN (0, 5, 10, 15, 20));
ALTER TABLE rooms ADD COLUMN out_of_turn_penalty INTEGER NOT NULL DEFAULT 1
    CHECK (out_of_turn_penalty IN (0, 1));

-- Modo con el que se inicio la partida (copia del de la sala).
ALTER TABLE games ADD COLUMN game_mode TEXT NOT NULL DEFAULT 'no_mercy'
    CHECK (game_mode IN ('classic', 'no_mercy'));
-- Reloj de partida (espejo del estado del engine), tiempos en ms unix UTC.
-- remaining_ms NULL = partida sin limite de tiempo. Sin CHECK de signo: el
-- engine puede dejarlo en negativo en el mismo tick que termina la partida.
ALTER TABLE games ADD COLUMN remaining_ms INTEGER;
ALTER TABLE games ADD COLUMN clock_ref_ms INTEGER NOT NULL DEFAULT 0
    CHECK (clock_ref_ms >= 0);
ALTER TABLE games ADD COLUMN paused_until INTEGER NOT NULL DEFAULT 0
    CHECK (paused_until >= 0);

-- Indice parcial para ListTimedGames (vigilante del reloj cada 1 s): solo
-- contiene las partidas en curso con reloj, normalmente muy pocas filas.
-- La consulta debe repetir literalmente este WHERE para que SQLite lo use.
CREATE INDEX ix_games_timed
    ON games (id) WHERE status = 'playing' AND remaining_ms IS NOT NULL;
