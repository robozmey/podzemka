CREATE TABLE telegram_subscribers (
    chat_id BIGINT PRIMARY KEY,
    subscribed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
