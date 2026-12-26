package examples

import (
	"context"
	"errors"
	"testing"

	requests "github.com/cploutarchou/go-requests"
)

func Test_findPetsByTagWithSession(t *testing.T) {
	pets, err := findPetsByTagWithSession(context.Background(), "small")
	if err != nil || len(pets) != 5 {
		t.Errorf("got %d pets, %v, want 5", len(pets), err)
	}

	var httpErr *requests.HTTPError
	if _, err := findPetsByTagWithSession(context.Background(), ""); !errors.As(err, &httpErr) {
		t.Errorf("without a tag: error = %v, want an *HTTPError", err)
	}
}

func Test_placePetOrderWithSession(t *testing.T) {
	want := Order{PetId: 7, Quantity: 2, Id: 1, Complete: true, Status: "approved"}
	got, err := placePetOrderWithSession(context.Background(), want)
	if err != nil || *got != want {
		t.Errorf("got %+v, %v, want %+v", got, err, want)
	}
}
