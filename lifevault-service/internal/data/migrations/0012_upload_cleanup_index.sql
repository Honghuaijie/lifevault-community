ALTER TABLE media_upload_sessions
  ADD INDEX idx_media_upload_cleanup (status, expires_at, id);
