-- Billas Go v1.0 — DDL 39 tabel (Bab 11.2, kontrak persis).
-- Dijalankan `billas migrate` dalam 1 transaksi, idempotent.

PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL,
  updated_by INTEGER REFERENCES users(id),
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS users (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  username TEXT NOT NULL UNIQUE,
  password_hash TEXT NOT NULL,
  display_name TEXT NOT NULL,
  role TEXT NOT NULL DEFAULT 'admin' CHECK (role IN ('admin','operator','viewer')),
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  last_login_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS routers (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL UNIQUE,
  host TEXT NOT NULL,
  api_port INTEGER NOT NULL DEFAULT 8728 CHECK (api_port BETWEEN 1 AND 65535),
  api_username TEXT NOT NULL,
  api_password_encrypted TEXT NOT NULL,
  use_tls INTEGER NOT NULL DEFAULT 0 CHECK (use_tls IN (0,1)),
  tls_insecure INTEGER NOT NULL DEFAULT 0 CHECK (tls_insecure IN (0,1)),
  tls_cert_fingerprint_sha256 TEXT NOT NULL DEFAULT '',
  is_default INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0,1)),
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  nodara_enabled INTEGER NOT NULL DEFAULT 1 CHECK (nodara_enabled IN (0,1)),
  nodara_last_success_at TEXT,
  nodara_last_error TEXT NOT NULL DEFAULT '',
  wan_interface TEXT NOT NULL DEFAULT '',
  telemetry_last_success_at TEXT,
  telemetry_last_error TEXT NOT NULL DEFAULT '',
  backup_password_encrypted TEXT,
  backup_schedule TEXT NOT NULL DEFAULT 'off'
    CHECK (backup_schedule IN ('off','daily','weekly')),
  backup_time TEXT NOT NULL DEFAULT '02:30'
    CHECK (backup_time GLOB '[0-2][0-9]:[0-5][0-9]'),
  backup_weekday INTEGER NOT NULL DEFAULT 1 CHECK (backup_weekday BETWEEN 0 AND 6),
  backup_retain_count INTEGER NOT NULL DEFAULT 14
    CHECK (backup_retain_count BETWEEN 1 AND 365),
  notes TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_routers_one_default
  ON routers(is_default) WHERE is_default = 1;

CREATE TABLE IF NOT EXISTS network_nodes (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  router_id INTEGER NOT NULL REFERENCES routers(id),
  parent_id INTEGER REFERENCES network_nodes(id),
  olt_device_id INTEGER REFERENCES olts(id),
  type TEXT NOT NULL CHECK (type IN ('olt','pon','odc','odp')),
  nama TEXT NOT NULL,
  wilayah TEXT NOT NULL DEFAULT '',
  wilayah_manual INTEGER NOT NULL DEFAULT 0 CHECK (wilayah_manual IN (0,1)),
  lat REAL CHECK (lat IS NULL OR (lat BETWEEN -90 AND 90)),
  lng REAL CHECK (lng IS NULL OR (lng BETWEEN -180 AND 180)),
  suffix TEXT NOT NULL DEFAULT '',
  urut_wilayah INTEGER,
  kode_tampil TEXT NOT NULL DEFAULT '',
  kapasitas_port INTEGER CHECK (kapasitas_port IS NULL OR kapasitas_port > 0),
  catatan TEXT NOT NULL DEFAULT '',
  deleted_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  CHECK ((lat IS NULL) = (lng IS NULL))
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_network_nodes_kode_tampil
  ON network_nodes(router_id, kode_tampil)
  WHERE kode_tampil <> '' AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_network_nodes_parent ON network_nodes(parent_id);
CREATE INDEX IF NOT EXISTS idx_network_nodes_router_type
  ON network_nodes(router_id, type);
CREATE INDEX IF NOT EXISTS idx_network_nodes_olt_device
  ON network_nodes(olt_device_id);

CREATE TABLE IF NOT EXISTS packages (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  code TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  service_type TEXT NOT NULL CHECK (service_type IN ('hotspot','pppoe')),
  price_idr INTEGER NOT NULL CHECK (price_idr > 0),
  duration_days INTEGER CHECK (duration_days IS NULL OR duration_days > 0),
  billing_period_months INTEGER CHECK (billing_period_months IS NULL OR billing_period_months > 0),
  profile_name TEXT NOT NULL DEFAULT '',
  rate_limit TEXT NOT NULL DEFAULT '',
  upload_max_kbps INTEGER CHECK (upload_max_kbps IS NULL OR upload_max_kbps BETWEEN 64 AND 10000000),
  download_max_kbps INTEGER CHECK (download_max_kbps IS NULL OR download_max_kbps BETWEEN 64 AND 10000000),
  upload_burst_ratio_pct INTEGER CHECK (upload_burst_ratio_pct IS NULL OR upload_burst_ratio_pct BETWEEN 100 AND 400),
  download_burst_ratio_pct INTEGER CHECK (download_burst_ratio_pct IS NULL OR download_burst_ratio_pct BETWEEN 100 AND 400),
  burst_threshold_pct INTEGER CHECK (burst_threshold_pct IS NULL OR burst_threshold_pct BETWEEN 10 AND 95),
  burst_limit_at_pct INTEGER CHECK (burst_limit_at_pct IS NULL OR burst_limit_at_pct BETWEEN 1 AND 100),
  burst_time_sec INTEGER CHECK (burst_time_sec IS NULL OR burst_time_sec BETWEEN 1 AND 60),
  burst_priority INTEGER CHECK (burst_priority IS NULL OR burst_priority BETWEEN 1 AND 8),
  rate_applied_router_id INTEGER REFERENCES routers(id),
  rate_applied_target_kind TEXT CHECK (rate_applied_target_kind IS NULL OR rate_applied_target_kind IN ('ppp','hotspot','queue')),
  rate_applied_target_name TEXT NOT NULL DEFAULT '',
  rate_applied_hash TEXT NOT NULL DEFAULT '',
  rate_applied_at TEXT,
  available_on_captive INTEGER NOT NULL DEFAULT 0 CHECK (available_on_captive IN (0,1)),
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  sort_order INTEGER NOT NULL DEFAULT 0,
  description TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  CHECK (
    (service_type = 'hotspot' AND duration_days IS NOT NULL) OR
    (service_type = 'pppoe' AND billing_period_months IS NOT NULL)
  )
);

CREATE TABLE IF NOT EXISTS customers (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  customer_code TEXT NOT NULL UNIQUE,
  full_name TEXT NOT NULL,
  phone TEXT NOT NULL DEFAULT '',
  email TEXT NOT NULL DEFAULT '',
  address TEXT NOT NULL DEFAULT '',
  pppoe_username TEXT UNIQUE,
  pppoe_password_encrypted TEXT,
  portal_password_hash TEXT,
  package_id INTEGER REFERENCES packages(id),
  router_id INTEGER REFERENCES routers(id),
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','isolated','stopped')),
  billing_anchor_day INTEGER CHECK (billing_anchor_day BETWEEN 1 AND 31),
  paid_until TEXT,
  service_guaranteed_until TEXT,
  balance_idr INTEGER NOT NULL DEFAULT 0 CHECK (balance_idr >= 0),
  odp_id INTEGER REFERENCES network_nodes(id),
  wilayah TEXT NOT NULL DEFAULT '',
  wilayah_manual INTEGER NOT NULL DEFAULT 0 CHECK (wilayah_manual IN (0,1)),
  lat REAL CHECK (lat IS NULL OR (lat BETWEEN -90 AND 90)),
  lng REAL CHECK (lng IS NULL OR (lng BETWEEN -180 AND 180)),
  suffix TEXT NOT NULL DEFAULT '',
  ikut_hitung INTEGER NOT NULL DEFAULT 1 CHECK (ikut_hitung IN (0,1)),
  secret_enabled INTEGER NOT NULL DEFAULT 1 CHECK (secret_enabled IN (0,1)),
  secret_seen_at TEXT,
  secret_missed_syncs INTEGER NOT NULL DEFAULT 0 CHECK (secret_missed_syncs >= 0),
  last_logged_out_at TEXT,
  monitor_label TEXT NOT NULL DEFAULT '',
  monitor_note TEXT NOT NULL DEFAULT '',
  notes TEXT NOT NULL DEFAULT '',
  stopped_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_customers_status_paid_until
  ON customers(status, paid_until);
CREATE INDEX IF NOT EXISTS idx_customers_guarantee
  ON customers(service_guaranteed_until);
CREATE INDEX IF NOT EXISTS idx_customers_odp ON customers(odp_id);
CREATE INDEX IF NOT EXISTS idx_customers_router_pppoe
  ON customers(router_id, pppoe_username);

CREATE TABLE IF NOT EXISTS invoices (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  invoice_number TEXT NOT NULL UNIQUE,
  customer_id INTEGER NOT NULL REFERENCES customers(id),
  package_id INTEGER NOT NULL REFERENCES packages(id),
  base_amount INTEGER NOT NULL CHECK (base_amount > 0),
  unique_code INTEGER NOT NULL DEFAULT 0 CHECK (unique_code >= 0),
  payable_amount INTEGER NOT NULL CHECK (payable_amount > 0),
  qr_string TEXT,
  period_start TEXT NOT NULL,
  period_end TEXT NOT NULL,
  due_date TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'unpaid'
    CHECK (status IN ('unpaid','paid','expired','cancelled')),
  source TEXT NOT NULL DEFAULT 'manual'
    CHECK (source IN ('manual','cron','prepaid','double_pay','persistent')),
  paid_at TEXT,
  paid_amount INTEGER CHECK (paid_amount IS NULL OR paid_amount >= 0),
  payment_method TEXT,
  payment_ref TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  CHECK (payable_amount = base_amount + unique_code),
  CHECK (period_end >= period_start)
);
CREATE INDEX IF NOT EXISTS idx_invoices_customer_status_due
  ON invoices(customer_id, status, due_date, id);
CREATE INDEX IF NOT EXISTS idx_invoices_payable_status
  ON invoices(payable_amount, status);

CREATE TABLE IF NOT EXISTS orders (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  public_token TEXT NOT NULL UNIQUE,
  source TEXT NOT NULL CHECK (source IN ('hotspot','captive_portal')),
  package_id INTEGER NOT NULL REFERENCES packages(id),
  customer_id INTEGER REFERENCES customers(id),
  router_id INTEGER REFERENCES routers(id),
  client_ip TEXT NOT NULL DEFAULT '',
  client_mac TEXT NOT NULL DEFAULT '',
  amount INTEGER NOT NULL CHECK (amount > 0),
  unique_code INTEGER NOT NULL DEFAULT 0 CHECK (unique_code >= 0),
  payable_amount INTEGER NOT NULL CHECK (payable_amount > 0),
  status TEXT NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending','paid','expired','cancelled','failed')),
  expires_at TEXT NOT NULL,
  paid_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  CHECK (payable_amount = amount + unique_code)
);
CREATE INDEX IF NOT EXISTS idx_orders_status_expires
  ON orders(status, expires_at);
CREATE INDEX IF NOT EXISTS idx_orders_mac_status
  ON orders(client_mac, status);

CREATE TABLE IF NOT EXISTS vouchers (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  order_id INTEGER NOT NULL UNIQUE REFERENCES orders(id),
  package_id INTEGER NOT NULL REFERENCES packages(id),
  router_id INTEGER REFERENCES routers(id),
  username TEXT NOT NULL UNIQUE,
  password_encrypted TEXT NOT NULL,
  source TEXT NOT NULL CHECK (source IN ('hotspot','captive')),
  profile_name TEXT NOT NULL DEFAULT '',
  expires_at TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'active'
    CHECK (status IN ('active','revoked','expired')),
  password_shown_at TEXT,
  revoked_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_vouchers_status_expires
  ON vouchers(status, expires_at);

CREATE TABLE IF NOT EXISTS customer_payment_accounts (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  customer_id INTEGER NOT NULL REFERENCES customers(id),
  provider TEXT NOT NULL,
  account_type TEXT NOT NULL CHECK (account_type IN ('persistent_va','qris_unique')),
  account_ref TEXT,
  account_number TEXT,
  qr_string TEXT,
  qris_unique_ref TEXT,
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','inactive')),
  raw_json_masked TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE (customer_id, provider, account_type)
);
CREATE INDEX IF NOT EXISTS idx_cpa_qris_ref
  ON customer_payment_accounts(qris_unique_ref);

CREATE TABLE IF NOT EXISTS payment_transactions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  provider TEXT NOT NULL,
  provider_ref TEXT,
  merchant_ref TEXT NOT NULL UNIQUE,
  order_id INTEGER REFERENCES orders(id),
  invoice_id INTEGER REFERENCES invoices(id),
  customer_id INTEGER REFERENCES customers(id),
  payment_account_id INTEGER REFERENCES customer_payment_accounts(id),
  amount INTEGER NOT NULL CHECK (amount > 0),
  status TEXT NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending','paid','failed','expired','mismatch','unmatched')),
  payment_method TEXT NOT NULL DEFAULT '',
  qr_string TEXT,
  payment_url TEXT,
  va_number TEXT,
  raw_response_masked TEXT,
  expires_at TEXT,
  paid_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_pt_provider_ref
  ON payment_transactions(provider, provider_ref) WHERE provider_ref IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_pt_status_created
  ON payment_transactions(status, created_at);

CREATE TABLE IF NOT EXISTS webhook_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  provider TEXT NOT NULL,
  event_key TEXT NOT NULL,
  provider_ref TEXT,
  merchant_ref TEXT,
  amount INTEGER,
  status TEXT NOT NULL DEFAULT 'received'
    CHECK (status IN ('received','processed','duplicate','invalid','mismatch','unmatched','ignored')),
  signature_valid INTEGER NOT NULL DEFAULT 0 CHECK (signature_valid IN (0,1)),
  simulated INTEGER NOT NULL DEFAULT 0 CHECK (simulated IN (0,1)),
  raw_body_hash TEXT NOT NULL,
  payload_masked TEXT,
  error_message TEXT NOT NULL DEFAULT '',
  processed_at TEXT,
  created_at TEXT NOT NULL,
  UNIQUE (provider, event_key)
);
CREATE INDEX IF NOT EXISTS idx_webhook_status_created
  ON webhook_events(status, created_at);

CREATE TABLE IF NOT EXISTS captive_portal_sessions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  session_token_hash TEXT NOT NULL UNIQUE,
  router_id INTEGER REFERENCES routers(id),
  ssid TEXT NOT NULL,
  client_ip TEXT NOT NULL DEFAULT '',
  client_mac TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending','ordered','paid','expired')),
  order_id INTEGER REFERENCES orders(id),
  expires_at TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_captive_status_expires
  ON captive_portal_sessions(status, expires_at);

CREATE TABLE IF NOT EXISTS customer_qris_codes (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  customer_id INTEGER NOT NULL REFERENCES customers(id),
  fixed_code INTEGER NOT NULL CHECK (fixed_code > 0),
  base_amount INTEGER NOT NULL CHECK (base_amount > 0),
  payable_amount INTEGER NOT NULL CHECK (payable_amount > 0),
  status TEXT NOT NULL DEFAULT 'active'
    CHECK (status IN ('active','quarantine','released')),
  assigned_at TEXT NOT NULL,
  released_at TEXT,
  quarantine_until TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  CHECK (payable_amount = base_amount + fixed_code)
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_qris_code_one_active_customer
  ON customer_qris_codes(customer_id) WHERE status = 'active';
CREATE UNIQUE INDEX IF NOT EXISTS idx_qris_code_active_payable
  ON customer_qris_codes(payable_amount) WHERE status = 'active';
CREATE INDEX IF NOT EXISTS idx_qris_code_quarantine
  ON customer_qris_codes(status, quarantine_until, payable_amount);

CREATE TABLE IF NOT EXISTS manual_qris_payments (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  customer_id INTEGER REFERENCES customers(id),
  invoice_id INTEGER REFERENCES invoices(id),
  claim_type TEXT NOT NULL CHECK (claim_type IN ('claim','unmatched','double_pay')),
  claimed_amount INTEGER NOT NULL CHECK (claimed_amount > 0),
  verified_amount INTEGER CHECK (verified_amount IS NULL OR verified_amount > 0),
  payable_amount_snapshot INTEGER,
  status TEXT NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending','confirmed','rejected','unmatched','matched')),
  claimed_at TEXT NOT NULL,
  verified_at TEXT,
  verified_by INTEGER REFERENCES users(id),
  bank_ref_note TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_manual_qris_status_claimed
  ON manual_qris_payments(status, claimed_at);
CREATE INDEX IF NOT EXISTS idx_manual_qris_amount_status
  ON manual_qris_payments(claimed_amount, status);

CREATE TABLE IF NOT EXISTS simulator_runs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  admin_user_id INTEGER NOT NULL REFERENCES users(id),
  provider TEXT NOT NULL,
  target_type TEXT NOT NULL CHECK (target_type IN ('order','invoice','payment_account')),
  target_id INTEGER NOT NULL,
  event TEXT NOT NULL,
  mode TEXT NOT NULL CHECK (mode IN ('sign','bypass')),
  status TEXT NOT NULL,
  request_masked TEXT,
  response_masked TEXT,
  signature_masked TEXT,
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS api_tester_runs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  admin_user_id INTEGER NOT NULL REFERENCES users(id),
  provider TEXT NOT NULL,
  method TEXT NOT NULL,
  path TEXT NOT NULL,
  status_code INTEGER,
  duration_ms INTEGER,
  request_masked TEXT,
  response_masked TEXT,
  error_message TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS retry_queue (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  job_type TEXT NOT NULL,
  router_id INTEGER REFERENCES routers(id),
  payload_json TEXT NOT NULL,
  dedupe_key TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending','running','succeeded','failed','dead')),
  attempts INTEGER NOT NULL DEFAULT 0,
  max_attempts INTEGER NOT NULL DEFAULT 10,
  next_attempt_at TEXT NOT NULL,
  locked_at TEXT,
  last_error TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_retry_dedupe_open
  ON retry_queue(dedupe_key) WHERE status IN ('pending','running');
CREATE INDEX IF NOT EXISTS idx_retry_due
  ON retry_queue(status, next_attempt_at, id);

CREATE TABLE IF NOT EXISTS sessions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  token_hash TEXT NOT NULL UNIQUE,
  user_type TEXT NOT NULL CHECK (user_type IN ('admin','operator','viewer','customer')),
  user_id INTEGER NOT NULL,
  csrf_token_hash TEXT NOT NULL,
  ingress TEXT NOT NULL DEFAULT 'public' CHECK (ingress IN ('public','zerotier','lan','tailscale')),
  ip_address TEXT NOT NULL DEFAULT '',
  user_agent TEXT NOT NULL DEFAULT '',
  expires_at TEXT NOT NULL,
  last_seen_at TEXT NOT NULL,
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at);

CREATE TABLE IF NOT EXISTS rate_limits (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  bucket_key TEXT NOT NULL,
  window_start TEXT NOT NULL,
  count INTEGER NOT NULL DEFAULT 0,
  expires_at TEXT NOT NULL,
  UNIQUE (bucket_key, window_start)
);
CREATE INDEX IF NOT EXISTS idx_rate_limits_expires ON rate_limits(expires_at);

CREATE TABLE IF NOT EXISTS job_state (
  task_name TEXT PRIMARY KEY,
  last_started_at TEXT,
  last_finished_at TEXT,
  last_status TEXT NOT NULL DEFAULT 'never',
  last_summary_json TEXT,
  next_run_at TEXT,
  locked_until TEXT
);

CREATE TABLE IF NOT EXISTS burst_presets (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  service_type TEXT NOT NULL DEFAULT 'any'
    CHECK (service_type IN ('any','pppoe','hotspot','queue')),
  upload_max_kbps INTEGER NOT NULL CHECK (upload_max_kbps BETWEEN 64 AND 10000000),
  download_max_kbps INTEGER NOT NULL CHECK (download_max_kbps BETWEEN 64 AND 10000000),
  upload_burst_ratio_pct INTEGER NOT NULL DEFAULT 200
    CHECK (upload_burst_ratio_pct BETWEEN 100 AND 400),
  download_burst_ratio_pct INTEGER NOT NULL DEFAULT 200
    CHECK (download_burst_ratio_pct BETWEEN 100 AND 400),
  threshold_pct INTEGER NOT NULL DEFAULT 75 CHECK (threshold_pct BETWEEN 10 AND 95),
  limit_at_pct INTEGER NOT NULL DEFAULT 50 CHECK (limit_at_pct BETWEEN 1 AND 100),
  burst_time_sec INTEGER NOT NULL DEFAULT 8 CHECK (burst_time_sec BETWEEN 1 AND 60),
  priority INTEGER NOT NULL DEFAULT 8 CHECK (priority BETWEEN 1 AND 8),
  is_builtin INTEGER NOT NULL DEFAULT 0 CHECK (is_builtin IN (0,1)),
  created_by INTEGER REFERENCES users(id),
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_burst_presets_name_ci
  ON burst_presets(lower(name));

CREATE TABLE IF NOT EXISTS burst_journal (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  kind TEXT NOT NULL CHECK (kind IN ('calc','apply','restore')),
  status TEXT NOT NULL DEFAULT 'succeeded'
    CHECK (status IN ('running','succeeded','failed','conflict','unverified')),
  client_request_id TEXT UNIQUE,
  payload_hash TEXT NOT NULL DEFAULT '',
  result_id TEXT NOT NULL DEFAULT '',
  input_json TEXT NOT NULL,
  result_json TEXT NOT NULL,
  package_id INTEGER REFERENCES packages(id),
  router_id INTEGER REFERENCES routers(id),
  target_kind TEXT CHECK (target_kind IS NULL OR target_kind IN ('ppp','hotspot','queue')),
  target_routeros_id TEXT NOT NULL DEFAULT '',
  target_name TEXT NOT NULL DEFAULT '',
  previous_fields_json TEXT,
  applied_fields_json TEXT,
  previous_raw_json TEXT,
  readback_raw_json TEXT,
  restore_of_id INTEGER REFERENCES burst_journal(id),
  error_message TEXT NOT NULL DEFAULT '',
  actor_user_id INTEGER REFERENCES users(id),
  ip_address TEXT NOT NULL DEFAULT '',
  ingress TEXT NOT NULL DEFAULT 'public'
    CHECK (ingress IN ('public','zerotier','lan','tailscale')),
  created_at TEXT NOT NULL,
  finished_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_burst_journal_created
  ON burst_journal(created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_burst_journal_package
  ON burst_journal(package_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_burst_journal_target
  ON burst_journal(router_id, target_kind, target_name, created_at DESC);

CREATE TABLE IF NOT EXISTS pppoe_presence (
  customer_id INTEGER PRIMARY KEY REFERENCES customers(id),
  router_id INTEGER NOT NULL REFERENCES routers(id),
  online INTEGER NOT NULL DEFAULT 0 CHECK (online IN (0,1)),
  session_count INTEGER NOT NULL DEFAULT 0 CHECK (session_count >= 0),
  ip_address TEXT NOT NULL DEFAULT '',
  caller_id TEXT NOT NULL DEFAULT '',
  uptime_sec INTEGER NOT NULL DEFAULT 0 CHECK (uptime_sec >= 0),
  last_online_at TEXT,
  last_offline_at TEXT,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_presence_router_online
  ON pppoe_presence(router_id, online);

CREATE TABLE IF NOT EXISTS unmapped_secrets (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  router_id INTEGER NOT NULL REFERENCES routers(id),
  pppoe_username TEXT NOT NULL,
  profile TEXT NOT NULL DEFAULT '',
  secret_enabled INTEGER NOT NULL DEFAULT 1 CHECK (secret_enabled IN (0,1)),
  online INTEGER NOT NULL DEFAULT 0 CHECK (online IN (0,1)),
  ip_address TEXT NOT NULL DEFAULT '',
  caller_id TEXT NOT NULL DEFAULT '',
  first_seen_at TEXT NOT NULL,
  last_seen_at TEXT NOT NULL,
  UNIQUE (router_id, pppoe_username)
);
CREATE INDEX IF NOT EXISTS idx_unmapped_router_online
  ON unmapped_secrets(router_id, online);

CREATE TABLE IF NOT EXISTS node_status_state (
  node_id INTEGER PRIMARY KEY REFERENCES network_nodes(id),
  status TEXT NOT NULL DEFAULT 'abu'
    CHECK (status IN ('hijau','kuning','kuning_tua','merah','abu')),
  eligible INTEGER NOT NULL DEFAULT 0 CHECK (eligible >= 0),
  online INTEGER NOT NULL DEFAULT 0 CHECK (online >= 0),
  offline INTEGER NOT NULL DEFAULT 0 CHECK (offline >= 0),
  persen_offline INTEGER NOT NULL DEFAULT 0
    CHECK (persen_offline BETWEEN 0 AND 100),
  burst INTEGER NOT NULL DEFAULT 0 CHECK (burst IN (0,1)),
  certainty TEXT NOT NULL DEFAULT 'dugaan'
    CHECK (certainty IN ('dugaan','terkonfirmasi_onu','bertentangan')),
  onu_offline_eligible INTEGER NOT NULL DEFAULT 0 CHECK (onu_offline_eligible >= 0),
  onu_online_eligible INTEGER NOT NULL DEFAULT 0 CHECK (onu_online_eligible >= 0),
  onu_unknown_eligible INTEGER NOT NULL DEFAULT 0 CHECK (onu_unknown_eligible >= 0),
  candidate_since TEXT,
  down_since TEXT,
  episode_key TEXT NOT NULL DEFAULT '',
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS nodara_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  router_id INTEGER REFERENCES routers(id),
  node_id INTEGER REFERENCES network_nodes(id),
  customer_id INTEGER REFERENCES customers(id),
  olt_id INTEGER REFERENCES olts(id),
  onu_id INTEGER REFERENCES onu_devices(id),
  endpoint_id INTEGER REFERENCES monitored_endpoints(id),
  jenis TEXT NOT NULL CHECK (jenis IN
    ('customer_online','customer_offline','node_down','node_pulih',
     'sync_putus','sync_pulih','secret_hilang','secret_kembali',
     'onu_online','onu_offline','onu_rx_lemah','onu_rx_pulih',
     'olt_sync_putus','olt_sync_pulih',
     'telemetry_putus','telemetry_pulih',
     'endpoint_online','endpoint_offline',
     'router_backup_sukses','router_backup_gagal')),
  severity TEXT NOT NULL DEFAULT 'info'
    CHECK (severity IN ('info','warning','critical')),
  pesan TEXT NOT NULL,
  terdampak INTEGER NOT NULL DEFAULT 0 CHECK (terdampak >= 0),
  total INTEGER NOT NULL DEFAULT 0 CHECK (total >= 0),
  episode_key TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_nodara_events_created
  ON nodara_events(created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_nodara_events_node
  ON nodara_events(node_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_nodara_events_customer
  ON nodara_events(customer_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_nodara_events_olt
  ON nodara_events(olt_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_nodara_events_onu
  ON nodara_events(onu_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_nodara_events_endpoint
  ON nodara_events(endpoint_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_nodara_events_jenis_created
  ON nodara_events(jenis, created_at DESC);

CREATE TABLE IF NOT EXISTS notification_channels (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  provider TEXT NOT NULL CHECK (provider IN ('telegram','webhook')),
  nama TEXT NOT NULL,
  config_json TEXT NOT NULL DEFAULT '{}',
  secret_ref TEXT NOT NULL DEFAULT '',
  min_severity TEXT NOT NULL DEFAULT 'warning'
    CHECK (min_severity IN ('info','warning','critical')),
  cooldown_sec INTEGER NOT NULL DEFAULT 900 CHECK (cooldown_sec >= 0),
  enabled INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0,1)),
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE (provider, nama)
);

CREATE TABLE IF NOT EXISTS notification_outbox (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  channel_id INTEGER NOT NULL REFERENCES notification_channels(id),
  event_id INTEGER REFERENCES nodara_events(id),
  dedup_key TEXT NOT NULL,
  payload_json TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'antre'
    CHECK (status IN ('antre','terkirim','gagal','kedaluwarsa')),
  attempts INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0),
  next_retry_at TEXT NOT NULL,
  last_error TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  sent_at TEXT,
  UNIQUE (channel_id, dedup_key)
);
CREATE INDEX IF NOT EXISTS idx_outbox_status_retry
  ON notification_outbox(status, next_retry_at);

CREATE TABLE IF NOT EXISTS geocode_cache (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  lat_bulat REAL NOT NULL,
  lng_bulat REAL NOT NULL,
  provider TEXT NOT NULL,
  hasil_json TEXT NOT NULL,
  created_at TEXT NOT NULL,
  UNIQUE (provider, lat_bulat, lng_bulat)
);

CREATE TABLE IF NOT EXISTS maintenance_windows (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  node_id INTEGER REFERENCES network_nodes(id),
  mulai_at TEXT NOT NULL,
  selesai_at TEXT NOT NULL,
  alasan TEXT NOT NULL DEFAULT '',
  created_by INTEGER REFERENCES users(id),
  created_at TEXT NOT NULL,
  CHECK (selesai_at > mulai_at)
);
CREATE INDEX IF NOT EXISTS idx_maintenance_node_time
  ON maintenance_windows(node_id, mulai_at, selesai_at);

CREATE TABLE IF NOT EXISTS olts (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  router_id INTEGER NOT NULL REFERENCES routers(id),
  name TEXT NOT NULL,
  host TEXT NOT NULL,
  snmp_port INTEGER NOT NULL DEFAULT 161 CHECK (snmp_port BETWEEN 1 AND 65535),
  snmp_version TEXT NOT NULL DEFAULT 'v2c' CHECK (snmp_version IN ('v1','v2c')),
  profile_key TEXT NOT NULL DEFAULT 'generic',
  custom_oid_json TEXT NOT NULL DEFAULT '{}',
  community_read_encrypted TEXT NOT NULL,
  community_write_encrypted TEXT,
  poll_interval_sec INTEGER CHECK (poll_interval_sec IS NULL OR poll_interval_sec BETWEEN 15 AND 3600),
  onu_web_scheme TEXT NOT NULL DEFAULT 'http' CHECK (onu_web_scheme IN ('http','https')),
  onu_web_port INTEGER NOT NULL DEFAULT 80 CHECK (onu_web_port BETWEEN 1 AND 65535),
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  last_success_at TEXT,
  last_error TEXT NOT NULL DEFAULT '',
  last_onu_count INTEGER NOT NULL DEFAULT 0 CHECK (last_onu_count >= 0),
  notes TEXT NOT NULL DEFAULT '',
  deleted_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_olts_router_name
  ON olts(router_id, lower(name)) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_olts_router_active
  ON olts(router_id, is_active);

CREATE TABLE IF NOT EXISTS onu_devices (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  olt_id INTEGER NOT NULL REFERENCES olts(id),
  onu_index TEXT NOT NULL,
  sn TEXT NOT NULL DEFAULT '',
  mac TEXT NOT NULL DEFAULT '',
  name TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'unknown'
    CHECK (status IN ('online','offline','unknown')),
  rx_dbm_x10 INTEGER CHECK (rx_dbm_x10 IS NULL OR rx_dbm_x10 BETWEEN -500 AND 100),
  tx_dbm_x10 INTEGER CHECK (tx_dbm_x10 IS NULL OR tx_dbm_x10 BETWEEN -500 AND 100),
  rx_state TEXT NOT NULL DEFAULT 'unknown'
    CHECK (rx_state IN ('normal','weak','los','unknown')),
  distance_m INTEGER CHECK (distance_m IS NULL OR distance_m >= 0),
  ip_address TEXT NOT NULL DEFAULT '',
  customer_id INTEGER REFERENCES customers(id),
  link_source TEXT NOT NULL DEFAULT '' CHECK (link_source IN ('','manual','auto')),
  linked_by INTEGER REFERENCES users(id),
  linked_at TEXT,
  missing_polls INTEGER NOT NULL DEFAULT 0 CHECK (missing_polls >= 0),
  first_seen_at TEXT NOT NULL,
  last_seen_at TEXT NOT NULL,
  last_online_at TEXT,
  last_offline_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE (olt_id, onu_index),
  CHECK ((customer_id IS NULL) = (link_source = ''))
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_onu_customer
  ON onu_devices(customer_id) WHERE customer_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_onu_olt_status ON onu_devices(olt_id, status);
CREATE INDEX IF NOT EXISTS idx_onu_mac ON onu_devices(mac) WHERE mac <> '';
CREATE INDEX IF NOT EXISTS idx_onu_sn ON onu_devices(sn) WHERE sn <> '';

CREATE TABLE IF NOT EXISTS onu_rx_samples (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  onu_id INTEGER NOT NULL REFERENCES onu_devices(id),
  rx_dbm_x10 INTEGER NOT NULL CHECK (rx_dbm_x10 BETWEEN -500 AND 100),
  sampled_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_onu_rx_samples_onu_time
  ON onu_rx_samples(onu_id, sampled_at DESC);

CREATE TABLE IF NOT EXISTS monitored_endpoints (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  router_id INTEGER NOT NULL REFERENCES routers(id),
  customer_id INTEGER REFERENCES customers(id),
  odp_id INTEGER REFERENCES network_nodes(id),
  name TEXT NOT NULL,
  ip_address TEXT NOT NULL,
  queue_name TEXT NOT NULL DEFAULT '',
  label TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT '',
  wilayah TEXT NOT NULL DEFAULT '',
  wilayah_manual INTEGER NOT NULL DEFAULT 0 CHECK (wilayah_manual IN (0,1)),
  lat REAL CHECK (lat IS NULL OR (lat BETWEEN -90 AND 90)),
  lng REAL CHECK (lng IS NULL OR (lng BETWEEN -180 AND 180)),
  online INTEGER NOT NULL DEFAULT 0 CHECK (online IN (0,1)),
  fail_count INTEGER NOT NULL DEFAULT 0 CHECK (fail_count >= 0),
  latency_ms INTEGER CHECK (latency_ms IS NULL OR latency_ms >= 0),
  last_ping_at TEXT,
  last_online_at TEXT,
  last_offline_at TEXT,
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  deleted_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  CHECK ((lat IS NULL) = (lng IS NULL))
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_endpoints_router_ip
  ON monitored_endpoints(router_id, ip_address) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_endpoints_router_online
  ON monitored_endpoints(router_id, online);

CREATE TABLE IF NOT EXISTS bw_daily (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  router_id INTEGER NOT NULL REFERENCES routers(id),
  interface_name TEXT NOT NULL,
  tanggal TEXT NOT NULL,
  rx_bytes INTEGER NOT NULL DEFAULT 0 CHECK (rx_bytes >= 0),
  tx_bytes INTEGER NOT NULL DEFAULT 0 CHECK (tx_bytes >= 0),
  updated_at TEXT NOT NULL,
  UNIQUE (router_id, interface_name, tanggal)
);
CREATE INDEX IF NOT EXISTS idx_bw_daily_router_tanggal
  ON bw_daily(router_id, tanggal DESC);

CREATE TABLE IF NOT EXISTS router_backups (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  router_id INTEGER NOT NULL REFERENCES routers(id),
  filename TEXT NOT NULL UNIQUE,
  size_bytes INTEGER NOT NULL DEFAULT 0 CHECK (size_bytes >= 0),
  sha256 TEXT NOT NULL DEFAULT '',
  trigger_kind TEXT NOT NULL CHECK (trigger_kind IN ('manual','scheduled','cli')),
  status TEXT NOT NULL DEFAULT 'running'
    CHECK (status IN ('running','success','failed','deleted','missing')),
  error_masked TEXT NOT NULL DEFAULT '',
  created_by INTEGER REFERENCES users(id),
  started_at TEXT NOT NULL,
  finished_at TEXT,
  deleted_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_router_backups_router_started
  ON router_backups(router_id, started_at DESC);

CREATE TABLE IF NOT EXISTS app_license (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  app_id TEXT NOT NULL UNIQUE,
  tier TEXT NOT NULL DEFAULT '',
  max_routers INTEGER CHECK (max_routers IS NULL OR max_routers > 0),
  max_olts INTEGER CHECK (max_olts IS NULL OR max_olts > 0),
  payload_json TEXT NOT NULL DEFAULT '',
  signature TEXT NOT NULL DEFAULT '',
  expires_at TEXT,
  activated_by INTEGER REFERENCES users(id),
  activated_at TEXT,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS audit_trail (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  actor_type TEXT NOT NULL CHECK (actor_type IN ('admin','operator','viewer','customer','system','provider')),
  actor_id INTEGER,
  action TEXT NOT NULL,
  entity_type TEXT NOT NULL DEFAULT '',
  entity_id INTEGER,
  metadata_masked TEXT,
  ip_address TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_audit_action_created
  ON audit_trail(action, created_at);
CREATE INDEX IF NOT EXISTS idx_audit_entity
  ON audit_trail(entity_type, entity_id, created_at);
