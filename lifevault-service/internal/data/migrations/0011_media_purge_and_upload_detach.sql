ALTER TABLE media
  ADD COLUMN purging_at DATETIME(3) DEFAULT NULL AFTER purge_at;

ALTER TABLE media
  ADD KEY idx_media_purging_at (purging_at);

ALTER TABLE media_upload_sessions
  DROP FOREIGN KEY fk_media_upload_sessions_event;

ALTER TABLE media_upload_sessions
  MODIFY COLUMN event_id BIGINT UNSIGNED NULL DEFAULT NULL;

ALTER TABLE media_upload_sessions
  ADD CONSTRAINT fk_media_upload_sessions_event
  FOREIGN KEY (event_id) REFERENCES events (id)
  ON DELETE RESTRICT ON UPDATE RESTRICT;
