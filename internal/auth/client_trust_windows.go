//go:build windows

package auth

import "os"

// checkSavedClientTrusted is a no-op on Windows: its permission bits do not
// map onto the POSIX owner/mode model the Unix check relies on. The client ID
// in use is still shown when a saved client is loaded.
func checkSavedClientTrusted(string, os.FileInfo) error {
	return nil
}
