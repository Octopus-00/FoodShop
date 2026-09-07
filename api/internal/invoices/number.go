package invoices

import (
	"crypto/rand"
	"errors"
	"io"
)

const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

type NumberGenerator struct{ source io.Reader }

func NewNumberGenerator() *NumberGenerator { return &NumberGenerator{source: rand.Reader} }

func NewNumberGeneratorWithReader(source io.Reader) *NumberGenerator {
	return &NumberGenerator{source: source}
}

func (generator *NumberGenerator) Suffix() (string, error) {
	if generator == nil || generator.source == nil {
		return "", errors.New("invoice random source missing")
	}
	result := make([]byte, 6)
	buffer := []byte{0}
	for index := range result {
		for {
			if _, err := io.ReadFull(generator.source, buffer); err != nil {
				return "", err
			}
			// 252 est le plus grand multiple de 36 inférieur à 256. Rejeter les
			// quatre autres octets évite tout biais modulo.
			if buffer[0] < 252 {
				result[index] = alphabet[int(buffer[0])%len(alphabet)]
				break
			}
		}
	}
	return string(result), nil
}
