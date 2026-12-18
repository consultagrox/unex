-- 003_house_rules.sql: reglas opcionales de sala (v4), apagadas por defecto.
--
-- rule_7_swap: el 7 intercambia la mano con otro jugador.
-- rule_0_rotate: el 0 rota las manos en el sentido de juego.
-- Igual que 002: ALTER TABLE ... ADD COLUMN sobre la tabla STRICT, con tipo
-- declarado, NOT NULL, DEFAULT constante y CHECK. Las salas existentes
-- quedan con 0/0 (reglas apagadas), que cumplen el CHECK.

ALTER TABLE rooms ADD COLUMN rule_7_swap INTEGER NOT NULL DEFAULT 0
    CHECK (rule_7_swap IN (0, 1));
ALTER TABLE rooms ADD COLUMN rule_0_rotate INTEGER NOT NULL DEFAULT 0
    CHECK (rule_0_rotate IN (0, 1));
