ALTER TABLE media_processing_jobs
  MODIFY COLUMN next_run_at DATETIME(3) NULL DEFAULT NULL,
  ADD COLUMN lease_token VARCHAR(64) NOT NULL DEFAULT '',
  ADD COLUMN lease_expires_at DATETIME(3) NULL DEFAULT NULL,
  ADD COLUMN result_key VARCHAR(1024) NOT NULL DEFAULT '',
  ADD COLUMN result_etag VARCHAR(255) NOT NULL DEFAULT '',
  ADD COLUMN result_size_bytes BIGINT NOT NULL DEFAULT 0,
  ADD INDEX idx_media_jobs_v2_schedule (job_type, status, next_run_at, id),
  ADD INDEX idx_media_jobs_v2_lease (job_type, status, lease_expires_at, id);
