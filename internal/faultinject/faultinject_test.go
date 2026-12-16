package faultinject

import (
	"testing"
)

func TestHelperPoint(t *testing.T) {
	if !InChild() {
		t.Skip("helper process only")
	}
	Point("a")
	Point("b")
	Point("b")
}

func TestCrashAtNamedPoint(t *testing.T) {
	Crash(t, "TestHelperPoint", "a")
	Crash(t, "TestHelperPoint", "b")
	Crash(t, "TestHelperPoint", "b@2")
	Run(t, "TestHelperPoint")
	Run(t, "TestHelperPoint", EnvPoint+"=other")
}

func TestUnreachedPointIsReported(t *testing.T) {
	ft := &fakeT{TB: t}
	func() {
		defer func() { _ = recover() }()
		Crash(ft, "TestHelperPoint", "never")
	}()
	if !ft.failed {
		t.Fatal("a point that is never reached must fail Crash")
	}
}

type fakeT struct {
	testing.TB
	failed bool
}

func (f *fakeT) Helper() {}
func (f *fakeT) Fatalf(string, ...any) {
	f.failed = true
	panic("fatal")
}
