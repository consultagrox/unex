-- 006_special_capacity.sql: regla opcional "ganar con carta especial" y
-- capacidad de sala elegible (v7).
--
-- special_win: 1 permite terminar la mano con una carta especial (accion o
-- comodin). Default 0: la ultima carta debe ser un numero.
-- max_players: capacidad de la sala, 2..12 (antes fija en 6).
ALTER TABLE rooms ADD COLUMN special_win INTEGER NOT NULL DEFAULT 0
    CHECK (special_win IN (0, 1));
ALTER TABLE rooms ADD COLUMN max_players INTEGER NOT NULL DEFAULT 6
    CHECK (max_players BETWEEN 2 AND 12);
