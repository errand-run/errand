package dirlock

import (
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/errand-run/errand/internal/kit"
)

// one at a time: what each holder does in it is never mixed with another's
func TestOneAtATime(t *testing.T) {
	dir := t.TempDir()
	lock, count := filepath.Join(dir, "l.lock"), filepath.Join(dir, "count")
	_ = os.WriteFile(count, []byte("0"), 0o644)
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 10 {
				release, _, err := Take(lock, Me("count", ""), How{})
				if err != nil {
					t.Error(err)
					return
				}
				b, _ := os.ReadFile(count)
				n, _ := strconv.Atoi(string(b))
				_ = os.WriteFile(count, []byte(strconv.Itoa(n+1)), 0o644)
				release()
			}
		}()
	}
	wg.Wait()
	if b, _ := os.ReadFile(count); string(b) != "160" {
		t.Errorf("counted %s of 160", b)
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Errorf("left beside it: %d entries", len(left))
	}
}

// another machine's lock: waited for while it says it is there, taken over once it said nothing for too long
func TestAnotherMachinesLock(t *testing.T) {
	lock := filepath.Join(t.TempDir(), "l.lock")
	other := Holder{V: 1, Host: "elsewhere", Pid: 4242, Since: 1.0, Started: 1}
	_ = os.Mkdir(lock, 0o755)
	_ = kit.WriteRecord(filepath.Join(lock, "intent.json"), other)
	var told Holder
	if _, waited, err := Take(lock, Me("x", ""), How{Wait: 500 * time.Millisecond, Waits: func(h Holder) { told = h }}); err != ErrBusy || !waited || told.Host != "elsewhere" {
		t.Fatalf("held, and said by whom: %v %v %+v", err, waited, told)
	}
	old := time.Now().Add(-2 * Stale)
	_ = os.Chtimes(filepath.Join(lock, "intent.json"), old, old)
	release, _, err := Take(lock, Me("x", ""), How{Wait: time.Second})
	if err != nil {
		t.Fatalf("silent for too long: taken over: %v", err)
	}
	release()
	if kit.Exists(lock) {
		t.Error("let go of: still there")
	}
}

// a lock of this machine whose process is gone: taken over at once; of many that see it so, one at a time holds it
func TestAGoneProcessesLock(t *testing.T) {
	dir := t.TempDir()
	lock := filepath.Join(dir, "l.lock")
	_ = os.Mkdir(lock, 0o755)
	_ = kit.WriteRecord(filepath.Join(lock, "intent.json"), Holder{V: 1, Host: Me("", "").Host, Pid: 999999, Since: "long ago"})
	var mu sync.Mutex
	in, most := 0, 0
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			release, _, err := Take(lock, Me("x", ""), How{Wait: 10 * time.Second})
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			in++
			most = max(most, in)
			mu.Unlock()
			time.Sleep(20 * time.Millisecond)
			mu.Lock()
			in--
			mu.Unlock()
			release()
		}()
	}
	wg.Wait()
	if most != 1 {
		t.Errorf("held by %d at once", most)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("left: %d entries", len(left))
	}
}

// one that let go of too late, once another took it over, leaves the other's lock
func TestLetGoOfOnlyOnesOwn(t *testing.T) {
	lock := filepath.Join(t.TempDir(), "l.lock")
	release, _, err := Take(lock, Me("first", ""), How{})
	if err != nil {
		t.Fatal(err)
	}
	other := Holder{V: 1, Host: "elsewhere", Pid: 7, Since: 1.0, Started: 2}
	_ = kit.WriteRecord(filepath.Join(lock, "intent.json"), other) // taken over meanwhile
	release()
	if !kit.Exists(filepath.Join(lock, "intent.json")) {
		t.Error("the other's lock was removed")
	}
}

// what a run uses is in use while it runs, not once it let go, nor once its process is gone
func TestInUse(t *testing.T) {
	env := filepath.Join(t.TempDir(), "env")
	if InUse(env) {
		t.Fatal("never used: in use")
	}
	done := Use(env, "a run")
	if !InUse(env) || LastUsed(env).IsZero() {
		t.Fatal("used: not in use")
	}
	done()
	if InUse(env) {
		t.Fatal("let go of: still in use")
	}
	_ = kit.WriteRecord(filepath.Join(env+".inuse", "gone.json"), Holder{V: 1, Host: Me("", "").Host, Pid: 999999, Since: "long ago"})
	if InUse(env) || kit.Exists(filepath.Join(env+".inuse", "gone.json")) {
		t.Fatal("a process that is gone: in use")
	}
}

// Who waits reads who holds it: Windows lets no directory be renamed while a file in it is open.
func TestLetGoWhileLookedAt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	release, _, err := Take(path, Me("a test", ""), How{})
	if err != nil {
		t.Fatal(err)
	}
	looked, err := os.Open(filepath.Join(path, "intent.json"))
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(100 * time.Millisecond)
		looked.Close()
	}()
	release()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the lock is still there: %v", err)
	}
}
