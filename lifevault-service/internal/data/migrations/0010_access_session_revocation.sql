ALTER TABLE accounts
  ADD COLUMN token_version BIGINT UNSIGNED NOT NULL DEFAULT 1 AFTER status;

ALTER TABLE auth_sessions
  ADD COLUMN session_key CHAR(36) NOT NULL DEFAULT '' AFTER id,
  ADD COLUMN token_version BIGINT UNSIGNED NOT NULL DEFAULT 1 AFTER account_id;

-- 旧访问令牌没有版本和会话标识，升级时整体推进版本使其失效。
UPDATE accounts SET token_version = token_version + 1;

-- 保留现有 refresh token 会话，让客户端刷新后获得新格式的访问令牌。
UPDATE auth_sessions s
JOIN accounts a ON a.id = s.account_id
SET s.session_key = IF(s.session_key = '', UUID(), s.session_key),
    s.token_version = a.token_version;

ALTER TABLE auth_sessions
  ADD KEY idx_auth_sessions_session_key (session_key);
