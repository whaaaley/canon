package safe

import "fmt"

type Panic struct {
	Value any
}

func (p *Panic) Error() string { return fmt.Sprintf("panic: %v", p.Value) }

func (p *Panic) Unwrap() error {
	err, _ := p.Value.(error)
	return err
}

func Do(fn func() error) (err error) {
	defer catch(&err)
	return fn()
}

func catch(err *error) {
	if r := recover(); r != nil {
		*err = &Panic{Value: r}
	}
}
