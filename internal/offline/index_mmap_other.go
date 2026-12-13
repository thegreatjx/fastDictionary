//go:build !unix && !android

package offline

import "os"

func readFlatIndexBytes(path string) ([]byte, func() error, error) {
	data, err := os.ReadFile(path)
	return data, nil, err
}
