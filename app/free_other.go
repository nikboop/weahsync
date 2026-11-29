//go:build !linux

package main

// freeSpace на ПК (режим проверки) места не считает.
func freeSpace(dir string) (uint64, error) {
	return 1 << 40, nil
}
