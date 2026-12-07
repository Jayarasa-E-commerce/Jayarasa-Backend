-- +goose Up
CREATE TABLE public.account_sessions (
    id_hash BYTEA PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    encrypted_tokens BYTEA NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_account_sessions_expires_at ON public.account_sessions (expires_at);
CREATE INDEX idx_account_sessions_user_id ON public.account_sessions (user_id);

ALTER TABLE public.account_sessions ENABLE ROW LEVEL SECURITY;

-- +goose Down
DROP TABLE public.account_sessions;
