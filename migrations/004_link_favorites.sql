-- 卡片收藏按用户记录：自己的卡片和成员可见的共享卡片共用同一张表，互不影响。
CREATE TABLE IF NOT EXISTS link_favorites (
 user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 link_id INTEGER NOT NULL REFERENCES links(id) ON DELETE CASCADE,
 created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
 PRIMARY KEY(user_id,link_id)
);
CREATE INDEX IF NOT EXISTS idx_link_favorites_link ON link_favorites(link_id);