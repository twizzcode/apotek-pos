package service

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestRoleValid(t *testing.T) {
	for _, role := range []string{"user", "admin", "apoteker"} {
		if !roleValid(role) {
			t.Fatalf("role %q harus valid", role)
		}
	}
	if roleValid("pemilik") {
		t.Fatal("role tidak dikenal harus ditolak")
	}
}

func TestUserMenolakInputSebelumAksesDB(t *testing.T) {
	s := &UserService{}
	ctx := context.Background()
	for _, err := range []error{
		s.Buat(ctx, "Nama", "user", "1234567", "user"),
		s.Buat(ctx, "Nama", "user", strings.Repeat("é", 7), "user"),
		s.Buat(ctx, "Nama", "user", strings.Repeat("é", 37), "user"),
		s.Buat(ctx, "Nama", strings.Repeat("a", 51), "password", "user"),
		s.SetRole(ctx, 1, 1, "apoteker"),
		s.SetRole(ctx, 2, 1, "admin"),
	} {
		var invalid *ValidasiError
		if !errors.As(err, &invalid) {
			t.Fatalf("ingin ValidasiError, dapat %v", err)
		}
	}
}
