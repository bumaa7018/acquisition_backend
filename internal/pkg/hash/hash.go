package hash

import (
	"crypto/md5"
	"crypto/subtle"
	"encoding/hex"

	"golang.org/x/crypto/bcrypt"
)

func Password(plain string) (string, error) {
	sum := md5.Sum([]byte(plain))
	return hex.EncodeToString(sum[:]), nil
}

func IsMD5(hashed string) bool {
	if len(hashed) != md5.Size*2 {
		return false
	}
	_, err := hex.DecodeString(hashed)
	return err == nil
}

func ComparePassword(hashed, plain string) bool {
	// Шинээр үүсгэсэн нууц үг MD5 хэлбэрээр хадгалагдана.
	if IsMD5(hashed) {
		sum := md5.Sum([]byte(plain))
		got := hex.EncodeToString(sum[:])
		return subtle.ConstantTimeCompare([]byte(hashed), []byte(got)) == 1
	}

	// Өмнө нь хадгалсан bcrypt hash-тай хэрэглэгчдийг нэвтрүүлж, password
	// солих/сэргээх хүртэл нийцтэй байлгана.
	return bcrypt.CompareHashAndPassword([]byte(hashed), []byte(plain)) == nil
}
