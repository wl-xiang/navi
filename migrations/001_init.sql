PRAGMA foreign_keys = ON;
CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')));
CREATE TABLE IF NOT EXISTS users (
 id INTEGER PRIMARY KEY, username TEXT NOT NULL UNIQUE COLLATE NOCASE, display_name TEXT NOT NULL DEFAULT '', password_hash TEXT NOT NULL,
 password_is_default INTEGER NOT NULL DEFAULT 0, role TEXT NOT NULL DEFAULT 'user', disabled INTEGER NOT NULL DEFAULT 0,
 preferences TEXT NOT NULL DEFAULT '{}', created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE TABLE IF NOT EXISTS sessions (
 id TEXT PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, token_hash TEXT NOT NULL UNIQUE,
 created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')), expires_at TEXT NOT NULL, user_agent TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS groups (
 id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, name TEXT NOT NULL, sort_key INTEGER NOT NULL,
 columns INTEGER NOT NULL DEFAULT 0, parent_id INTEGER NOT NULL DEFAULT 0, sort_mode TEXT NOT NULL DEFAULT 'manual', deleted_at TEXT NOT NULL DEFAULT '',
 created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')), updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_groups_name ON groups(user_id,name,parent_id) WHERE deleted_at='';
CREATE TABLE IF NOT EXISTS group_members (
 group_id INTEGER NOT NULL REFERENCES groups(id) ON DELETE CASCADE, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')), PRIMARY KEY(group_id,user_id)
);
CREATE TABLE IF NOT EXISTS links (
 id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, group_id INTEGER NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
 title TEXT NOT NULL, url TEXT NOT NULL, alt_url TEXT NOT NULL DEFAULT '', origin TEXT NOT NULL, host TEXT NOT NULL, domain TEXT NOT NULL,
 remark TEXT NOT NULL DEFAULT '', visibility TEXT NOT NULL DEFAULT 'private' CHECK(visibility IN('private','grouped','public')),
 icon_source TEXT NOT NULL DEFAULT 'auto', icon_key TEXT NOT NULL DEFAULT '', fetch_state TEXT NOT NULL DEFAULT 'pending',
 click_count INTEGER NOT NULL DEFAULT 0, last_opened_at TEXT NOT NULL DEFAULT '', check_state TEXT NOT NULL DEFAULT 'unknown', checked_at TEXT NOT NULL DEFAULT '',
 deleted_at TEXT NOT NULL DEFAULT '', sort_key INTEGER NOT NULL,
 created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')), updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE TABLE IF NOT EXISTS icons (
 hash TEXT PRIMARY KEY, content_type TEXT NOT NULL, size INTEGER NOT NULL, data BLOB NOT NULL,
 created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS idx_groups_user ON groups(user_id,sort_key);
CREATE INDEX IF NOT EXISTS idx_links_group ON links(group_id,sort_key);
CREATE INDEX IF NOT EXISTS idx_links_user ON links(user_id,group_id,sort_key);
CREATE INDEX IF NOT EXISTS idx_links_public ON links(visibility,user_id,group_id);
CREATE INDEX IF NOT EXISTS idx_members_user ON group_members(user_id,group_id);
CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id,expires_at);
CREATE INDEX IF NOT EXISTS idx_links_deleted ON links(deleted_at);
CREATE INDEX IF NOT EXISTS idx_groups_deleted ON groups(deleted_at);
INSERT OR IGNORE INTO settings(key,value) VALUES('site_title','Navi'),('site_logo',''),('site_favicon',''),('site_description','离线优先的团队导航'),('welcome_text','把常用的网站，放在一个地方。');
INSERT OR IGNORE INTO schema_migrations(version) VALUES(1);
