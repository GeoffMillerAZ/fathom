package tasks_test

import (
	"testing"

	"example.test/tasks"
)

func TestUpper(t *testing.T) {
	if tasks.Upper("a") != "A" {
		t.Fatal("upper")
	}
}
