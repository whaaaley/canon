package safe

import (
	"errors"
	"testing"
)

var errBoom = errors.New("boom")

func TestDo(t *testing.T) {
	if err := Do(func() error { return nil }); err != nil {
		t.Fatalf("err = %v", err)
	}
	if err := Do(func() error { return errBoom }); err != errBoom {
		t.Fatalf("err = %v, want boom itself", err)
	}
	var p *Panic
	if err := Do(func() error { panic("bad") }); !errors.As(err, &p) || err.Error() != "panic: bad" || len(p.Stack) == 0 {
		t.Fatalf("err = %v, want the panic's value and stack", err)
	}
	if err := Do(func() error { panic(errBoom) }); !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want it to wrap boom", err)
	}
}

func TestDoDoesNotAllocateWithoutAPanic(t *testing.T) {
	do := func() error { return nil }
	if n := testing.AllocsPerRun(100, func() { Do(do) }); n != 0 {
		t.Fatalf("Do allocates %v times when nothing panics, want 0", n)
	}
}
