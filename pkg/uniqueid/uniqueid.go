// Package uniqueid generates prefixed ULID primary keys, e.g. prd_01H....
package uniqueid

import (
	"crypto/rand"

	"github.com/oklog/ulid/v2"
)

func GeneratePK(prefix string) (string, error) {
	id, err := ulid.New(ulid.Now(), rand.Reader)
	if err != nil {
		return "", err
	}
	return prefix + "_" + id.String(), nil
}
