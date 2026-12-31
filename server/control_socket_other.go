//go:build !unix

package server

import "os"

func socketIdentityForPath(path string) (socketIdentity, error) {
	_, err := os.Stat(path)
	return socketIdentity{}, err
}

func removeControlSocketIfOwned(path string, _ socketIdentity) {
	_ = os.Remove(path)
}
