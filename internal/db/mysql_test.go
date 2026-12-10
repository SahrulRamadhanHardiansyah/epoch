package db

import (
	"errors"
	"strings"
	"testing"

	"epoch/internal/models"
)

func TestFriendlyNetworkErrorAuthFailure(t *testing.T) {
	conn := models.Connection{Username: "root", Database: "inventaris_aset_db", Host: "127.0.0.1", Port: 3307}

	cases := []struct {
		raw      string
		username string
		contains string
	}{
		{"Error 1045: Access denied for user 'root'@'localhost' (using password: YES)", "root", "access denied for user \"root\""},
		{"Error 1049: Unknown database 'inventaris_aset_db'", "root", "does not exist"},
		{"dial tcp 127.0.0.1:3307: connect: connection refused", "root", "nothing is listening"},
		{"dial tcp 10.0.0.5:3306: i/o timeout", "root", "timed out connecting"},
		{"tls: failed to verify certificate: x509: certificate signed by unknown authority", "root", "TLS negotiation failed"},
		{"pq: password authentication failed for user \"postgres\"", "postgres", "authentication failed for user \"postgres\""},
	}

	for _, tc := range cases {
		conn.Username = tc.username
		got := friendlyNetworkError(errors.New(tc.raw), conn)
		if !strings.Contains(strings.ToLower(got.Error()), strings.ToLower(tc.contains)) {
			t.Fatalf("friendlyNetworkError(%q) = %q, want it to contain %q", tc.raw, got.Error(), tc.contains)
		}
	}
}

func TestFriendlyNetworkErrorKeepsUnknownErrors(t *testing.T) {
	raw := errors.New("some brand new driver failure")
	if got := friendlyNetworkError(raw, models.Connection{}); got.Error() != raw.Error() {
		t.Fatalf("unknown errors must pass through unchanged, got %q", got.Error())
	}
}

func TestFriendlyNetworkErrorAuthMentionsUserHostPort(t *testing.T) {
	conn := models.Connection{Username: "app_user", Database: "shop", Host: "db.internal", Port: 3306}
	got := friendlyNetworkError(errors.New("Access denied for user 'app_user'"), conn).Error()
	if !strings.Contains(got, "app_user") {
		t.Fatalf("auth error should name the user, got %q", got)
	}
	// A refused connection must point at the actual target so the user can check it.
	refused := friendlyNetworkError(errors.New("connection refused"), conn).Error()
	if !strings.Contains(refused, conn.Target()) {
		t.Fatalf("refused error should mention %q, got %q", conn.Target(), refused)
	}
}
