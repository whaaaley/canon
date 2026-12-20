package check

import (
	"fmt"
	"runtime"
	"sync"
	"testing"

	"github.com/whaaaley/canon/src/engine/text"
)

func TestOverlappingScansRestoreGOMAXPROCS(t *testing.T) {
	if runtime.NumCPU() < 2 {
		t.Skip("needs two processors to raise GOMAXPROCS")
	}
	previous := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(previous)
	order := make([]string, filesPerWorker+1)
	for i := range order {
		order[i] = fmt.Sprintf("f%d", i)
	}
	empty := ReadFunc(func(string) ([]byte, error) { return nil, nil })
	scan := func(opened, release chan struct{}) chan struct{} {
		var once sync.Once
		open := func() (Reader, error) {
			once.Do(func() {
				close(opened)
				<-release
			})
			return empty, nil
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			scanFiles(order, map[string][]*text.Claim{}, nil, open, map[result]bool{}, map[string]error{}, map[string]string{})
		}()
		return done
	}
	firstOpened, firstRelease := make(chan struct{}), make(chan struct{})
	secondOpened, secondRelease := make(chan struct{}), make(chan struct{})
	firstDone := scan(firstOpened, firstRelease)
	<-firstOpened
	secondDone := scan(secondOpened, secondRelease)
	<-secondOpened
	close(firstRelease)
	<-firstDone
	close(secondRelease)
	<-secondDone
	if got := runtime.GOMAXPROCS(0); got != 1 {
		t.Fatalf("GOMAXPROCS = %d after both scans, want 1", got)
	}
}
