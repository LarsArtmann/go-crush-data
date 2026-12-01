-- table: disabled_skills
CREATE TABLE disabled_skills (
    name TEXT PRIMARY KEY
);

-- table: enabled_skills
CREATE TABLE enabled_skills (
    name TEXT PRIMARY KEY
);

-- table: files
CREATE TABLE files (
    id TEXT PRIMARY KEY,
    session_id TEXT NOT NULL,
    path TEXT NOT NULL,
    content TEXT NOT NULL,
    version INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL,  -- Unix timestamp in seconds
    updated_at INTEGER NOT NULL,  -- Unix timestamp in seconds
    FOREIGN KEY (session_id) REFERENCES sessions (id) ON DELETE CASCADE,
    UNIQUE(path, session_id, version)
);

-- table: mcp_disabled_servers
CREATE TABLE mcp_disabled_servers (
    name TEXT PRIMARY KEY
);

-- table: mcp_enabled_servers
CREATE TABLE mcp_enabled_servers (
    name TEXT PRIMARY KEY
);

-- table: messages
CREATE TABLE messages (
    id TEXT PRIMARY KEY,
    session_id TEXT NOT NULL,
    role TEXT NOT NULL,
    parts TEXT NOT NULL default '[]',
    model TEXT,
    created_at INTEGER NOT NULL,  -- Unix timestamp in seconds
    updated_at INTEGER NOT NULL,  -- Unix timestamp in seconds
    finished_at INTEGER, provider TEXT, is_summary_message INTEGER DEFAULT 0 NOT NULL, prism_model_id TEXT, prism_model_name TEXT, prism_hypercredit_savings REAL, prism_dollar_savings REAL, model_name TEXT,  -- Unix timestamp in seconds
    FOREIGN KEY (session_id) REFERENCES sessions (id) ON DELETE CASCADE
);

-- table: read_files
CREATE TABLE read_files (
    session_id TEXT NOT NULL CHECK (session_id != ''),
    path TEXT NOT NULL CHECK (path != ''),
    read_at INTEGER NOT NULL,  -- Unix timestamp in seconds when file was last read
    FOREIGN KEY (session_id) REFERENCES sessions (id) ON DELETE CASCADE,
    PRIMARY KEY (path, session_id)
);

-- table: sessions
CREATE TABLE sessions (
    id TEXT PRIMARY KEY,
    parent_session_id TEXT,
    title TEXT NOT NULL,
    message_count INTEGER NOT NULL DEFAULT 0 CHECK (message_count >= 0),
    prompt_tokens  INTEGER NOT NULL DEFAULT 0 CHECK (prompt_tokens >= 0),
    completion_tokens  INTEGER NOT NULL DEFAULT 0 CHECK (completion_tokens>= 0),
    cost REAL NOT NULL DEFAULT 0.0 CHECK (cost >= 0.0),
    updated_at INTEGER NOT NULL,  -- Unix timestamp in seconds
    created_at INTEGER NOT NULL   -- Unix timestamp in seconds
, summary_message_id TEXT, todos TEXT, channel TEXT);

-- index: idx_files_created_at
CREATE INDEX idx_files_created_at ON files (created_at);

-- index: idx_files_path
CREATE INDEX idx_files_path ON files (path);

-- index: idx_files_session_id
CREATE INDEX idx_files_session_id ON files (session_id);

-- index: idx_messages_created_at
CREATE INDEX idx_messages_created_at ON messages (created_at);

-- index: idx_messages_role_created_at
CREATE INDEX idx_messages_role_created_at ON messages (role, created_at);

-- index: idx_messages_session_id
CREATE INDEX idx_messages_session_id ON messages (session_id);

-- index: idx_read_files_path
CREATE INDEX idx_read_files_path ON read_files (path);

-- index: idx_read_files_session_id
CREATE INDEX idx_read_files_session_id ON read_files (session_id);

-- index: idx_sessions_created_at
CREATE INDEX idx_sessions_created_at ON sessions (created_at);

-- trigger: update_files_updated_at
CREATE TRIGGER update_files_updated_at
AFTER UPDATE ON files
BEGIN
UPDATE files SET updated_at = strftime('%s', 'now')
WHERE id = new.id;
END;

-- trigger: update_messages_updated_at
CREATE TRIGGER update_messages_updated_at
AFTER UPDATE ON messages
BEGIN
UPDATE messages SET updated_at = strftime('%s', 'now')
WHERE id = new.id;
END;

-- trigger: update_session_message_count_on_delete
CREATE TRIGGER update_session_message_count_on_delete
AFTER DELETE ON messages
BEGIN
UPDATE sessions SET
    message_count = message_count - 1
WHERE id = old.session_id;
END;

-- trigger: update_session_message_count_on_insert
CREATE TRIGGER update_session_message_count_on_insert
AFTER INSERT ON messages
BEGIN
UPDATE sessions SET
    message_count = message_count + 1
WHERE id = new.session_id;
END;

-- trigger: update_sessions_updated_at
CREATE TRIGGER update_sessions_updated_at
AFTER UPDATE ON sessions
BEGIN
UPDATE sessions SET updated_at = strftime('%s', 'now')
WHERE id = new.id;
END;

