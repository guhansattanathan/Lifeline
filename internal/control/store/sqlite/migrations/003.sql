-- Only authenticated ciphertext. CA certificates and external references have no local key.
ALTER TABLE certificates ADD COLUMN sealed_key BLOB;
