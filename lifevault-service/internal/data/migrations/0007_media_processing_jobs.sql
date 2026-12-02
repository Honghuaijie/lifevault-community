CREATE TABLE IF NOT EXISTS media_processing_jobs (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  media_id BIGINT UNSIGNED NOT NULL,
  job_type VARCHAR(64) NOT NULL,
  status VARCHAR(32) NOT NULL,
  attempts INT NOT NULL DEFAULT 0,
  max_attempts INT NOT NULL DEFAULT 3,
  next_run_at DATETIME(3) NOT NULL,
  locked_at DATETIME(3) DEFAULT NULL,
  locked_by VARCHAR(128) NOT NULL DEFAULT '',
  last_error TEXT,
  PRIMARY KEY (id),
  UNIQUE KEY idx_media_processing_jobs_media_job_type (media_id, job_type),
  KEY idx_media_processing_jobs_locked_at (locked_at),
  KEY idx_media_processing_jobs_status_next_run (status, media_id, next_run_at),
  CONSTRAINT fk_media_processing_jobs_media FOREIGN KEY (media_id) REFERENCES media (id) ON DELETE CASCADE ON UPDATE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
