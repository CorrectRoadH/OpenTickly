package inprocess

import (
	"context"
	"net/http/httptest"
	"testing"
)

func TestUserRoundTrip(t *testing.T) {
	if _, ok := UserID(context.Background()); ok {
		t.Fatal("empty context carries an in-process user")
	}
	userID, ok := UserID(WithUser(context.Background(), 42))
	if !ok || userID != 42 {
		t.Fatalf("UserID = %d, %v; want 42, true", userID, ok)
	}
	if _, ok := UserID(WithUser(context.Background(), 0)); ok {
		t.Fatal("zero user ID accepted")
	}
}

func TestNetworkRequestsCannotCarryAUser(t *testing.T) {
	request := httptest.NewRequest("GET", "/api/v9/me", nil)
	request.Header.Set("X-Inprocess-User", "42")
	request.Header.Set("userKey", "42")
	if _, ok := UserID(request.Context()); ok {
		t.Fatal("a network request carried an in-process user")
	}
}
