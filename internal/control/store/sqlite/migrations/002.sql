-- NULL inherits the backend port. Compare explicit ports numerically.
ALTER TABLE health_check_policies ADD COLUMN probe_port INTEGER
    CHECK (probe_port BETWEEN 1 AND 65535);
UPDATE health_check_policies SET probe_port = port;
ALTER TABLE health_check_policies DROP COLUMN port;
ALTER TABLE health_check_policies RENAME COLUMN probe_port TO port;
