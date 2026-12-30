package testtree

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

type fatalRecorder struct {
	testing.TB
	failed bool
}

func (r *fatalRecorder) Fatalf(string, ...any) {
	r.failed = true
	runtime.Goexit()
}

func TestWithRefusesAPathOutsideTheRoot(t *testing.T) {
	outside := filepath.Join(filepath.Dir(t.TempDir()), "escaped.txt")
	recorder := &fatalRecorder{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		With(recorder, map[string]string{filepath.Join("..", "escaped.txt"): "x"})
	}()
	<-done
	if !recorder.failed {
		t.Fatal("With accepted a path outside its root")
	}
	if _, err := os.Stat(outside); err == nil {
		t.Fatal("With wrote outside its root")
	}
}
