-- Links de "esqueci minha senha". Só o hash (SHA-256) do código fica no banco:
-- quem ler o banco não consegue usar um link ainda válido.
CREATE TABLE recuperacoes_senha (
    token_hash  BYTEA       PRIMARY KEY,
    usuario_id  BIGINT      NOT NULL REFERENCES usuarios (id) ON DELETE CASCADE,
    criado_em   TIMESTAMPTZ NOT NULL DEFAULT now(),
    expira_em   TIMESTAMPTZ NOT NULL
);
CREATE INDEX recuperacoes_senha_usuario ON recuperacoes_senha (usuario_id);
