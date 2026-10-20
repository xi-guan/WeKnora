-- Fork migration: 000001_answer_feedbacks (own sequence, table fork_schema_migrations)
-- A user's rating of one assistant answer, plus the triage that turns a bad
-- answer into a regression question for the knowledge bases it searched.
DO $$ BEGIN RAISE NOTICE '[Fork migration 000001] Creating answer_feedbacks table'; END $$;

CREATE TABLE IF NOT EXISTS answer_feedbacks (
    id VARCHAR(36) PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id BIGINT NOT NULL,
    user_id VARCHAR(36) NOT NULL DEFAULT '',
    session_id VARCHAR(36) NOT NULL,
    message_id VARCHAR(36) NOT NULL,
    agent_id VARCHAR(64) NOT NULL DEFAULT '',
    knowledge_base_ids JSONB NOT NULL DEFAULT '[]',
    rating SMALLINT NOT NULL,
    comment TEXT NOT NULL DEFAULT '',
    expected_answer TEXT NOT NULL DEFAULT '',
    question TEXT NOT NULL DEFAULT '',
    earlier_questions JSONB NOT NULL DEFAULT '[]',
    answer TEXT NOT NULL DEFAULT '',
    error_type VARCHAR(32) NOT NULL DEFAULT '',
    status VARCHAR(16) NOT NULL DEFAULT 'open',
    must_contain JSONB NOT NULL DEFAULT '[]',
    must_not_contain JSONB NOT NULL DEFAULT '[]',
    regression BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP WITH TIME ZONE
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_answer_feedbacks_message
    ON answer_feedbacks (message_id)
    WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_answer_feedbacks_session ON answer_feedbacks (session_id);
CREATE INDEX IF NOT EXISTS idx_answer_feedbacks_kbs ON answer_feedbacks USING GIN (knowledge_base_ids);

COMMENT ON TABLE answer_feedbacks IS 'User ratings of assistant answers and their triage into regression questions';
COMMENT ON COLUMN answer_feedbacks.knowledge_base_ids IS 'Knowledge bases the rated answer searched, copied from the message execution context';
COMMENT ON COLUMN answer_feedbacks.rating IS '1 for a good answer, -1 for a bad one';
COMMENT ON COLUMN answer_feedbacks.question IS 'Copy of the user message, kept when the chat session is deleted';
COMMENT ON COLUMN answer_feedbacks.earlier_questions IS 'Copies of the earlier user messages of the session, oldest first, for replaying the turn';
COMMENT ON COLUMN answer_feedbacks.answer IS 'Copy of the rated answer, kept when the chat session is deleted';
COMMENT ON COLUMN answer_feedbacks.must_not_contain IS 'Words a replayed answer must not contain, e.g. a name the model invented';
