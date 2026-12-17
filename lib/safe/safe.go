package safe

import (
	"fmt"
	"runtime/debug"
)

type Panic struct {
	Value any
	Stack []byte
}

func (p *Panic) Error() string { return fmt.Sprintf("panic: %v", p.Value) }

func (p *Panic) Unwrap() error {
	err, _ := p.Value.(error)
	return err
}

type Result[T any] struct {
	Data T
	Err  error
}

func Call[T any](fn func() (T, error)) (data T, err error) {
	defer catch(&err)
	return fn()
}

func Do(fn func() error) (err error) {
	defer catch(&err)
	return fn()
}

func Async[T any](fn func() (T, error)) <-chan Result[T] {
	ch := make(chan Result[T], 1)
	go func() {
		data, err := Call(fn)
		ch <- Result[T]{data, err}
	}()
	return ch
}

func catch(err *error) {
	if r := recover(); r != nil {
		*err = &Panic{Value: r, Stack: debug.Stack()}
	}
}
