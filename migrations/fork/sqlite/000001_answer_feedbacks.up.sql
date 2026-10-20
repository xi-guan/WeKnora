-- Mirrors fork migration versioned/000001_answer_feedbacks:
-- user ratings of assistant answers and their triage into regression
-- questions.

CREATE TABLE IF NOT EXISTS answer_feedbacks (
    id VARCHAR(36) PRIMARY KEY,
    tenant_id INTEGER NOT NULL,
    user_id VARCHAR(36) NOT NULL DEFAULT '',
    session_id VARCHAR(36) NOT NULL,
    message_id VARCHAR(36) NOT NULL,
    agent_id VARCHAR(64) NOT NULL DEFAULT '',
    knowledge_base_ids TEXT NOT NULL DEFAULT '[]',
    rating INTEGER NOT NULL,
    comment TEXT NOT NULL DEFAULT '',
    expected_answer TEXT NOT NULL DEFAULT '',
    question TEXT NOT NULL DEFAULT '',
    earlier_questions TEXT NOT NULL DEFAULT '[]',
    answer TEXT NOT NULL DEFAULT '',
    error_type VARCHAR(32) NOT NULL DEFAULT '',
    status VARCHAR(16) NOT NULL DEFAULT 'open',
    must_contain TEXT NOT NULL DEFAULT '[]',
    must_not_contain TEXT NOT NULL DEFAULT '[]',
    regression INTEGER NOT NULL DEFAULT 0,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    deleted_at DATETIME
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_answer_feedbacks_message
    ON answer_feedbacks (message_id)
    WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_answer_feedbacks_session ON answer_feedbacks (session_id);
