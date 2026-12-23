package tasks

import "testing"

func TestDouble(t *testing.T) {
	if double(2) != "4" {
		t.Fatal("double")
	}
}

func TestBox(t *testing.T) {
	b := &Box{}
	if b.Add(2) != 2 || b.Name() != "2" {
		t.Fatal("box")
	}
}

func TestMax(t *testing.T) {
	shadowed := 3
	if Max(1, shadowed) != 3 {
		t.Fatal("max")
	}
}

func TestMain(m *testing.M) {
	m.Run()
}

func check(t *testing.T) {
	if viaHelper() != 1 {
		t.Fatal("helper")
	}
}

func TestHelper(t *testing.T) { check(t) }

func BenchmarkIt(b *testing.B) { benched() }
