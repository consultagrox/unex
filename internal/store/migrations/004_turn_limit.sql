-- 004_turn_limit.sql: limite de tiempo por turno (v6), en segundos.
--
-- 0 = sin limite. Las salas existentes quedan sin limite; las nuevas usan el
-- valor por defecto de la aplicacion (DefaultTurn). Igual que 002/003:
-- ALTER TABLE ... ADD COLUMN sobre la tabla STRICT con CHECK.

ALTER TABLE rooms ADD COLUMN turn_seconds INTEGER NOT NULL DEFAULT 0
    CHECK (turn_seconds IN (0, 15, 30, 60));
