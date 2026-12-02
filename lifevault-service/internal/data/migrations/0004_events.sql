CREATE TABLE IF NOT EXISTS events (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  deleted_at DATETIME(3) DEFAULT NULL,
  owner_id BIGINT UNSIGNED NOT NULL,
  plan_id BIGINT UNSIGNED NOT NULL,
  name VARCHAR(100) NOT NULL,
  event_date DATE NOT NULL,
  location VARCHAR(200) NOT NULL DEFAULT '',
  note_json JSON DEFAULT NULL,
  PRIMARY KEY (id),
  KEY idx_events_deleted_at (deleted_at),
  KEY idx_events_owner_deleted (owner_id, deleted_at),
  KEY idx_events_owner_plan_date (owner_id, plan_id, event_date),
  KEY fk_events_plan (plan_id),
  CONSTRAINT fk_events_plan FOREIGN KEY (plan_id) REFERENCES plans (id) ON DELETE RESTRICT ON UPDATE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
