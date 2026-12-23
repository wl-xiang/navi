-- 记录最近一次连接测试的延迟；-1 表示未测试或测试失败。
ALTER TABLE links ADD COLUMN latency_ms INTEGER NOT NULL DEFAULT -1;