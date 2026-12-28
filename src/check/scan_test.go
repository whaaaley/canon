package check

import (
	"fmt"
	"runtime"
	"slices"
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
	order, files := make([]int, 2*filesPerWorker), make([]string, 2*filesPerWorker)
	for i := range order {
		order[i], files[i] = i, fmt.Sprintf("f%d", i)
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
			scanFiles(&reads{files: files, order: order, first: make([]int32, len(files)+1)}, nil, open, map[result]bool{}, map[string]error{}, map[string]string{}, map[string]bool{})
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

func TestScanRaisesProcessorsOnlyForASecondWorker(t *testing.T) {
	if runtime.NumCPU() < 2 {
		t.Skip("needs two processors to raise GOMAXPROCS")
	}
	previous := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(previous)
	empty := ReadFunc(func(string) ([]byte, error) { return nil, nil })
	for _, test := range []struct {
		files, workers int
		raised         bool
	}{{255, 1, false}, {256, 2, true}} {
		order, files := make([]int, test.files), make([]string, test.files)
		for i := range order {
			order[i], files[i] = i, fmt.Sprintf("f%d", i)
		}
		workers, raised := 0, false
		open := func() (Reader, error) {
			workers++
			raised = runtime.GOMAXPROCS(0) > 1
			return empty, nil
		}
		scanFiles(&reads{files: files, order: order, first: make([]int32, len(files)+1)}, nil, open, map[result]bool{}, map[string]error{}, map[string]string{}, map[string]bool{})
		if workers != test.workers || raised != test.raised {
			t.Errorf("%d files: %d workers, raised %v, want %d, %v", test.files, workers, raised, test.workers, test.raised)
		}
	}
}

func TestExtendSharesTheListUntilAGap(t *testing.T) {
	files := []string{"a", "b", "c", "d", "e"}
	var run []string
	for _, end := range []int{2, 3, 5} {
		run = extend(run, files[:end])
		if shared := &run[0] == &files[1]; shared != (end < 5) {
			t.Errorf("after %s the run shares the list: %v", files[end-1], shared)
		}
	}
	if want := []string{"b", "c", "e"}; !slices.Equal(run, want) {
		t.Errorf("governed %v, want %v", run, want)
	}
	if want := []string{"a", "b", "c", "d", "e"}; !slices.Equal(files, want) {
		t.Errorf("the list became %v", files)
	}
}

func TestPlanReadsKeepsEachFilesClaimsInRuleOrder(t *testing.T) {
	one, two := &text.Claim{Value: "one"}, &text.Claim{Value: "two"}
	files := []string{"a", "b", "c", "d"}
	r := planReads([][]*text.Claim{{one}, nil, {two}}, [][]string{{"a", "c"}, {"b"}, {"c"}}, files)
	r.schedule("d")
	r.schedule("d")
	r.schedule("a")
	if want := []int{0, 2, 3}; !slices.Equal(r.order, want) {
		t.Errorf("reads %v, want %v", r.order, want)
	}
	for at, want := range [][]*text.Claim{{one}, nil, {one, two}, nil} {
		if got := r.claims[r.first[at]:r.first[at+1]]; !slices.Equal(got, want) {
			t.Errorf("%s has %d claims, want %d", files[at], len(got), len(want))
		}
	}
}

func TestBuildTreeLeavesTheCallersPathsAlone(t *testing.T) {
	paths := []string{"b/c", "a", "b/c", "a"}
	tree := buildTree(paths)
	if want := []string{"a", "b/c"}; !slices.Equal(tree.fileAll, want) {
		t.Errorf("files %v, want %v", tree.fileAll, want)
	}
	if want := []string{"b/c", "a", "b/c", "a"}; !slices.Equal(paths, want) {
		t.Errorf("the caller's paths became %v", paths)
	}
}
