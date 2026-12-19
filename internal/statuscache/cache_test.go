package statuscache

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestShareExpireAndCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var c Cache[int]
		var calls atomic.Int32
		read := func(ctx context.Context) (int, error) {
			n := int(calls.Add(1))
			time.Sleep(time.Second)
			return n, nil
		}
		for range 16 {
			go func() {
				v, err := c.Get(t.Context(), "a", time.Second, read)
				if v != 1 || err != nil {
					t.Errorf("%v %v", v, err)
				}
			}()
		}
		synctest.Wait()
		ctx, cancel := context.WithCancel(t.Context())
		go func() {
			_, err := c.Get(ctx, "a", time.Second, read)
			if !errors.Is(err, context.Canceled) {
				t.Error(err)
			}
		}()
		synctest.Wait()
		cancel()
		synctest.Wait()
		time.Sleep(time.Second)
		synctest.Wait()
		if calls.Load() != 1 {
			t.Fatal(calls.Load())
		}
		time.Sleep(time.Second)
		if v, _ := c.Get(t.Context(), "a", time.Second, read); v != 2 {
			t.Fatal(v)
		}
		if v, _ := c.Get(t.Context(), "b", time.Second, read); v != 3 {
			t.Fatal(v)
		}
	})
}

func TestClearDuringReadAndRetry(t *testing.T) {
	var c Cache[int]
	ok := func(context.Context) (int, error) { return 2, nil }
	c.Get(t.Context(), "a", time.Hour, func(ctx context.Context) (int, error) {
		c.Clear()
		c.Get(ctx, "a", time.Hour, ok)
		return 1, nil
	})
	if v, _ := c.Get(t.Context(), "a", time.Hour, nil); v != 2 {
		t.Fatal(v)
	}
	c.Clear()
	c.Get(t.Context(), "a", time.Hour, func(context.Context) (int, error) { return 0, errors.New("offline") })
	if v, _ := c.Get(t.Context(), "a", time.Hour, ok); v != 2 {
		t.Fatal(v)
	}
}

func TestCanceledLeaderDoesNotPoisonWaiter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var c Cache[int]
		ctx, cancel := context.WithCancel(t.Context())
		go c.Get(ctx, "a", time.Hour, func(ctx context.Context) (int, error) { <-ctx.Done(); return 0, ctx.Err() })
		synctest.Wait()
		go func() {
			v, err := c.Get(t.Context(), "a", time.Hour, func(context.Context) (int, error) { return 3, nil })
			if err != nil || v != 3 {
				t.Errorf("%v %v", v, err)
			}
		}()
		synctest.Wait()
		cancel()
		synctest.Wait()
	})
}
