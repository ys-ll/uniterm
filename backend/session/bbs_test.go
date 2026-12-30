package session

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestBBSKeepAlive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		done := make(chan struct{})
		count := 0
		go runBBSKeepAlive(done, func() error { count++; return nil })
		synctest.Wait()
		for _, want := range []int{1, 2} {
			time.Sleep(29 * time.Second)
			synctest.Wait()
			if count != want-1 {
				t.Fatal("premature heartbeat", count)
			}
			time.Sleep(time.Second)
			synctest.Wait()
			if count != want {
				t.Fatal("missed heartbeat", count)
			}
		}
		close(done)
		synctest.Wait()
		time.Sleep(time.Minute)
		synctest.Wait()
		if count != 2 {
			t.Fatal("heartbeat after close")
		}
	})
}
