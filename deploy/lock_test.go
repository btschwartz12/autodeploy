package deploy

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

func TestLockForIsPerService(t *testing.T) {
	d := New(zap.NewNop().Sugar(), "")
	assert.Same(t, d.lockFor("service-a"), d.lockFor("service-a"))
	assert.NotSame(t, d.lockFor("service-a"), d.lockFor("service-b"))
}

func TestLockForSerializesSameService(t *testing.T) {
	d := New(zap.NewNop().Sugar(), "")
	var inside, maxInside int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m := d.lockFor("service-a")
			m.Lock()
			defer m.Unlock()
			n := atomic.AddInt32(&inside, 1)
			for {
				cur := atomic.LoadInt32(&maxInside)
				if n <= cur || atomic.CompareAndSwapInt32(&maxInside, cur, n) {
					break
				}
			}
			time.Sleep(2 * time.Millisecond)
			atomic.AddInt32(&inside, -1)
		}()
	}
	wg.Wait()
	assert.EqualValues(t, 1, maxInside, "deploys of one service must not overlap")
}
