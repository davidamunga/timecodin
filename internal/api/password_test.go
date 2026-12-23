package api

import (
	"context"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// What the server itself uses, kept before init lowers it.
var realPasswordCost = passwordCost

// The tests sign people up and in hundreds of times. At full strength, under
// the race detector, that took most of the time CI spent.
func init() {
	passwordCost = bcrypt.MinCost
	dummyHash, _ = bcrypt.GenerateFromPassword([]byte("timecodin-dummy"), passwordCost)
}

func TestPasswordsAreHashedAtFullStrength(t *testing.T) {
	if realPasswordCost < 10 {
		t.Errorf("passwords are hashed at cost %d, want at least 10", realPasswordCost)
	}
	hash, err := (&Server{hashSlots: make(chan struct{}, 1)}).hashPassword(context.Background(), "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := bcrypt.Cost([]byte(hash)); got != passwordCost {
		t.Errorf("hashPassword used cost %d, want passwordCost, %d", got, passwordCost)
	}
}
