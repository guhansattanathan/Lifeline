//go:build !windows

package cli

import (
	"os/exec"
	"runtime"
)

// os.CreateTemp creates owner-only files on Unix.
func protect(data []byte, _ bool) ([]byte, error) { return data, nil }

func openBrowser(url string) error {
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	return exec.Command(name, url).Run()
}
