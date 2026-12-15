package legacyimport

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCanonicalFunding(t *testing.T) {
	long := "Улс, нийслэлийн төсөв, гадаадын зээл тусламжаар хэрэгжиж буй төсөл арга"
	for in, want := range map[string]string{
		"Нийслэл":                        "Нийслэл",
		"нийслэл":                        "Нийслэл",
		"  НИЙСЛЭЛ ":                     "Нийслэл",
		"Нийслэлийн төсөв":               "Нийслэл",
		"нийслэлийн  төсөв":              "Нийслэл",
		"Нийслэлийн төсөв - Улсын төсөв": "Нийслэл — Улсын төсөв",
		long:     long,
		"Дүүрэг": "Дүүрэг",
		"А - Б":  "А - Б",
		"-":      "-",
		"":       "",
	} {
		require.Equal(t, want, canonicalFunding(in), "%q", in)
	}
}
