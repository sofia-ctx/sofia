package php

import (
	"slices"
	"strings"
	"testing"
)

func TestSliceManyPreservesRequestOrderAndOriginalRange(t *testing.T) {
	first := "#[Marker]\r\n    public function run() {\r\n        return 'пример';\r\n    }"
	second := "public function run() {}"
	src := []byte("<?php\r\nnamespace Example;\r\nclass A {\r\n    " + first +
		"\r\n}\r\nclass B {\r\n    " + second + "\r\n}\r\n")

	got, available, err := SliceMany(src, []string{"B::run", "missing", "run", "A::run", "B::run"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"A", "A::run", "B", "B::run"}; !slices.Equal(available, want) {
		t.Fatalf("available = %v, want %v", available, want)
	}
	want := []SourceSlice{
		{Symbol: "B::run", Text: second, StartLine: 10, EndLine: 10},
		{Symbol: "missing"},
		{Symbol: "run"},
		{Symbol: "A::run", Text: first, StartLine: 4, EndLine: 7},
		{Symbol: "B::run", Text: second, StartLine: 10, EndLine: 10},
	}
	if len(got) != len(want) {
		t.Fatalf("slices = %+v, want %+v", got, want)
	}
	for i, expected := range want {
		result := got[i]
		if expected.Text == "" {
			_, _, legacyErr := Slice(src, expected.Symbol)
			if result.Err == nil || legacyErr == nil || result.Err.Error() != legacyErr.Error() {
				t.Fatalf("selector %q: error = %v, legacy error = %v", expected.Symbol, result.Err, legacyErr)
			}
			result.Err = nil
		}
		if result != expected {
			t.Errorf("slice %d = %+v, want %+v", i, result, expected)
		}
	}
}

func TestDeclarationsReturnsExactMethodsAndFunctions(t *testing.T) {
	src := []byte(`<?php
namespace One {
    class A {
        public function run() {
            function run() {}
        }
        public function runner() {}
        public function make() {
            return new class { public function run() {} };
        }
    }
    interface B { public function run(); }
}
namespace Two {
    function run() {}
    class A { public function run() {} }
    $callback = function () {};
    A::run();
}
`)
	got, err := Declarations(src, "run")
	if err != nil {
		t.Fatal(err)
	}
	want := []SourceSlice{
		{Symbol: "A::run", Text: "public function run() {\n            function run() {}\n        }", StartLine: 4, EndLine: 6},
		{Symbol: "run", Text: "function run() {}", StartLine: 5, EndLine: 5},
		{Symbol: "B::run", Text: "public function run();", StartLine: 12, EndLine: 12},
		{Symbol: "run", Text: "function run() {}", StartLine: 15, EndLine: 15},
		{Symbol: "A::run", Text: "public function run() {}", StartLine: 16, EndLine: 16},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("declarations = %+v, want %+v", got, want)
	}
	for _, symbol := range []string{"A", "A::run", "Run"} {
		if matches, err := Declarations(src, symbol); err != nil || len(matches) != 0 {
			t.Errorf("Declarations(%q) = %+v, %v", symbol, matches, err)
		}
	}
}

func TestSliceManyAndDeclarationsRejectPartialParse(t *testing.T) {
	src := []byte("<?php function run() {} function broken(")
	results, available, err := SliceMany(src, []string{"run", "broken"})
	if results != nil || available != nil || err == nil || !strings.Contains(err.Error(), "parse error") {
		t.Fatalf("SliceMany = %+v, %v, %v", results, available, err)
	}
	declarations, err := Declarations(src, "run")
	if declarations != nil || err == nil || !strings.Contains(err.Error(), "parse error") {
		t.Fatalf("Declarations = %+v, %v", declarations, err)
	}
}
