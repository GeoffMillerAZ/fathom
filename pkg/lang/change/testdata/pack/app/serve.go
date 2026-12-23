package app

import "example.test/pack/store"

// Serve answers one request.
func Serve(db *store.DB) error {
	_, err := Total(db, Request{ID: "a"})
	return err
}

// Idle names nothing here.
func Idle() {}
