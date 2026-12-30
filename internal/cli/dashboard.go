package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/guhansattanathan/LifelineLB/internal/control/auth"
)

func keyPath() (string, error) {
	root, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "lifeline", "owner.key"), nil
}

func SaveKey(path string, key auth.Key) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	data, err := protect(key[:], true)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "owner-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func LoadKey(path string) (auth.Key, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return auth.Key{}, err
	}
	data, err = protect(data, false)
	if err != nil || len(data) != 32 {
		return auth.Key{}, errors.New("invalid local owner key")
	}
	return auth.Key(data), nil
}

func DashboardURL(base string, key auth.Key) (string, error) {
	req := key.Request()
	body, err := json.Marshal(req)
	if err != nil {
		return "", err
	}
	client := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Post(base+"/api/v1/auth/cli", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var c auth.Challenge
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 1024)).Decode(&c) != nil {
		return "", errors.New("local Lifeline login refused")
	}
	token, ok := key.Token(req, c)
	if !ok {
		return "", errors.New("could not verify local Lifeline instance")
	}
	return base + "/dashboard#" + token, nil
}

func Dashboard(base string) error {
	path, err := keyPath()
	if err != nil {
		return err
	}
	key, err := LoadKey(path)
	if err != nil {
		return errors.New("no local login key available; run lifeline start as this user")
	}
	url, err := DashboardURL(base, key)
	if err != nil {
		return err
	}
	if err := openBrowser(url); err != nil {
		return errors.New("could not launch the default browser")
	}
	return nil
}
