package cli

import (
	"crypto/rand"
	"errors"
	"os"

	"github.com/guhansattanathan/LifelineLB/internal/control/keystore"
)

// TLSKeys opens a persistent master key independent of the rotating CLI key.
// Never replace a missing master when the database already contains local keys.
func TLSKeys(path string, allowCreate bool) (*keystore.Keys, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) && allowCreate {
		var master [32]byte
		rand.Read(master[:])
		defer clear(master[:])
		wrapped, err := protect(master[:], true)
		if err != nil {
			return nil, err
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return nil, err
		}
		_, err = f.Write(wrapped)
		if err == nil {
			err = f.Sync()
		}
		closeErr := f.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
		return keystore.New(master)
	}
	if err != nil {
		return nil, err
	}
	raw, err := protect(data, false)
	if err != nil || len(raw) != 32 {
		return nil, errors.New("invalid TLS master key")
	}
	defer clear(raw)
	return keystore.New([32]byte(raw))
}
