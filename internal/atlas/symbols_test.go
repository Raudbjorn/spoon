package atlas

import "testing"

func TestPythonFunctions(t *testing.T) {
	got := PythonFunctions([]byte("def turbo(x):\n    return x\n"))
	if len(got) != 1 || got[0] != "turbo" {
		t.Fatalf("%v", got)
	}
	if PythonFunctions([]byte("@@@")) != nil && len(PythonFunctions([]byte("@@@"))) != 0 {
		t.Fatal("garbage should not invent a function")
	}
}
