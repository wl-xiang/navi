INSERT OR IGNORE INTO settings(key,value) VALUES('site_favicon',''),('site_description','离线优先的团队导航');
UPDATE settings SET value='Navi' WHERE key='site_title' AND value='navi';
INSERT OR IGNORE INTO schema_migrations(version) VALUES(2);
