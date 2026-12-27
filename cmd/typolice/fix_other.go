//go:build !linux && !darwin

package main

import "errors"

func fixFile(_ string, _ []byte, _ func(string) (string, error)) error {
	return errors.New("--fix requires Linux or macOS. Use --diff to preview corrections")
}
