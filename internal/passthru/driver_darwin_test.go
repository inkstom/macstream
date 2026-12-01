package passthru

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"macstream/internal/diag"
)

func TestNativeDriverABIs(t *testing.T) {
	for _, name := range []string{"CAN", "KWP"} {
		t.Run(name, func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			kwp := name == "KWP"
			path := filepath.Join(t.TempDir(), "mock.dylib")
			define, address := "-DKWP=0", uint32(0x7E0)
			if kwp {
				define, address = "-DKWP=1", 0x19
			}
			if output, err := exec.Command("clang", "-dynamiclib", define, "testdata/driver.c", "-o", path).CombinedOutput(); err != nil {
				t.Fatalf("compile mock: %v\n%s", err, output)
			}
			driver, err := Open(path, "/dev/cu.test", kwp, address)
			if err != nil {
				t.Fatal(err)
			}
			defer driver.Close()
			session := diag.Session{Bus: driver, KLine: kwp, Address: address}
			for range 2 {
				value, err := session.ReadSignal(diag.Signals[0])
				if err != nil || value != 1726 {
					t.Fatalf("RPM = %v, %v", value, err)
				}
			}
		})
	}
}
