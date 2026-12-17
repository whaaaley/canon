package safe

import (
	"errors"
	"strings"
	"testing"
)

var errBoom = errors.New("boom")

func TestCall(t *testing.T) {
	t.Run("returns the function's data and error", func(t *testing.T) {
		data, err := Call(func() (int, error) { return 7, nil })
		if data != 7 || err != nil {
			t.Fatalf("got %d, %v", data, err)
		}
		_, err = Call(func() (int, error) { return 0, errBoom })
		if !errors.Is(err, errBoom) {
			t.Fatalf("err = %v, want boom", err)
		}
	})

	t.Run("turns a panic into an error with its value and stack", func(t *testing.T) {
		data, err := Call(func() (int, error) {
			var m map[string]int
			m["x"] = 1
			return 1, nil
		})
		var p *Panic
		if data != 0 || !errors.As(err, &p) || !strings.Contains(err.Error(), "nil map") || len(p.Stack) == 0 {
			t.Fatalf("data = %d, err = %v", data, err)
		}
	})

	t.Run("lets errors.Is see an error that was panicked", func(t *testing.T) {
		_, err := Call(func() (int, error) { panic(errBoom) })
		if !errors.Is(err, errBoom) {
			t.Fatalf("err = %v, want it to wrap boom", err)
		}
	})
}

func TestDo(t *testing.T) {
	if err := Do(func() error { panic("bad") }); err == nil || err.Error() != "panic: bad" {
		t.Fatalf("err = %v", err)
	}
	if err := Do(func() error { return nil }); err != nil {
		t.Fatalf("err = %v", err)
	}
}

func TestAsync(t *testing.T) {
	ok, bad := Async(func() (string, error) { return "done", nil }), Async(func() (string, error) { panic("bad") })
	if r := <-ok; r.Data != "done" || r.Err != nil {
		t.Fatalf("ok = %+v", r)
	}
	if r := <-bad; r.Data != "" || r.Err == nil {
		t.Fatalf("bad = %+v", r)
	}
}

func TestCallDoesNotAllocateWithoutAPanic(t *testing.T) {
	fn := func() (int, error) { return 1, nil }
	if n := testing.AllocsPerRun(100, func() { Call(fn) }); n != 0 {
		t.Fatalf("Call allocates %v times when nothing panics, want 0", n)
	}
	do := func() error { return nil }
	if n := testing.AllocsPerRun(100, func() { Do(do) }); n != 0 {
		t.Fatalf("Do allocates %v times when nothing panics, want 0", n)
	}
}
