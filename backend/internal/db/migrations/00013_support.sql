-- +goose Up
-- In-app help and support: one thread per conversation, answered from the admin panel.
CREATE TABLE support_threads (
  id bigserial PRIMARY KEY,
  public_id uuid UNIQUE NOT NULL DEFAULT gen_random_uuid(),
  user_id bigint NOT NULL REFERENCES users (id),
  topic text NOT NULL CHECK (topic IN ('number', 'payment', 'account', 'other')),
  order_id bigint REFERENCES orders (id),
  status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'answered', 'closed')),
  customer_unread boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX support_threads_user ON support_threads (user_id, updated_at DESC);
CREATE INDEX support_threads_status ON support_threads (status, updated_at DESC);

CREATE TABLE support_messages (
  id bigserial PRIMARY KEY,
  thread_id bigint NOT NULL REFERENCES support_threads (id),
  author text NOT NULL CHECK (author IN ('customer', 'support')),
  admin_id bigint REFERENCES admins (id),
  body text NOT NULL CHECK (length(btrim(body)) > 0 AND char_length(body) <= 4000),
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX support_messages_thread ON support_messages (thread_id, id);

-- +goose Down
DROP TABLE support_messages;
DROP TABLE support_threads;
