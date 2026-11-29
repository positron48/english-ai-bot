ALTER TABLE conversation_messages ADD COLUMN alternative JSONB,
    ADD COLUMN alternative_started_at TIMESTAMPTZ;

CREATE TABLE progress_voice_samples (
    id BIGSERIAL PRIMARY KEY,
    user_course_id BIGINT NOT NULL REFERENCES user_courses(id) ON DELETE CASCADE,
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    audio BYTEA NOT NULL
);
CREATE INDEX progress_voice_samples_by_course ON progress_voice_samples(user_course_id, id DESC);
