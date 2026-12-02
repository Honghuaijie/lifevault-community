ALTER TABLE media_upload_sessions ADD COLUMN fingerprint VARCHAR(64) NOT NULL DEFAULT '' AFTER sha256;
UPDATE media_upload_sessions SET fingerprint = sha256 WHERE fingerprint = '';
ALTER TABLE media ADD COLUMN fingerprint VARCHAR(64) NOT NULL DEFAULT '' AFTER sha256;
UPDATE media SET fingerprint = sha256 WHERE fingerprint = '';
ALTER TABLE media ADD UNIQUE KEY idx_media_event_fingerprint (event_id, fingerprint);
ALTER TABLE media DROP INDEX idx_media_event_sha256;
