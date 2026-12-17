//go:build !windows

package auth

import (
	"fmt"
	"os"
	"syscall"
)

// checkSavedClientTrusted refuses a saved OAuth client file that glasp did not
// write for the current user: it must be owned by the current user and not
// accessible by group or others (glasp writes it as 0600). This rejects a
// .glasp/client_secret.json planted in a repository, since a Git checkout
// creates files with 0644 and never 0600, so a cloned project cannot make
// glasp log in with someone else's OAuth client.
func checkSavedClientTrusted(path string, info os.FileInfo) error {
	if perm := info.Mode().Perm(); perm&0077 != 0 {
		return fmt.Errorf("saved OAuth client %s has mode %s but must be 0600 (only files written by 'glasp login --creds' are trusted); run 'glasp login --creds <client_secret.json>' again, or delete the file", path, perm)
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok && int(st.Uid) != os.Getuid() {
		return fmt.Errorf("saved OAuth client %s is not owned by the current user; run 'glasp login --creds <client_secret.json>' again, or delete the file", path)
	}
	return nil
}

// restrictToCurrentUser has nothing to add on Unix: the 0600 mode set when
// the file is created already limits it to the current user.
func restrictToCurrentUser(string) error {
	return nil
}
