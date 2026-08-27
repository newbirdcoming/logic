-- Logic Auth MySQL schema (users only).
-- Sessions + credentials_version hot cache live in Redis.
--
-- docker-compose mounts this to /docker-entrypoint-initdb.d (first empty volume only).
-- Manual (no local mysql client):
--   make mysql-init
-- or:
--   docker compose exec -T mysql mysql -uroot -prootpass < deploy/mysql/01_schema.sql

SET NAMES utf8mb4;

CREATE DATABASE IF NOT EXISTS `logic`
  DEFAULT CHARACTER SET utf8mb4
  DEFAULT COLLATE utf8mb4_unicode_ci;

USE `logic`;

CREATE TABLE IF NOT EXISTS `users` (
  `id` VARCHAR(36) NOT NULL,
  `username` VARCHAR(64) NOT NULL,
  `password_hash` VARCHAR(255) NOT NULL,
  `credentials_version` BIGINT NOT NULL DEFAULT 1,
  `created_at` DATETIME(6) NOT NULL,
  `updated_at` DATETIME(6) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_users_username` (`username`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
