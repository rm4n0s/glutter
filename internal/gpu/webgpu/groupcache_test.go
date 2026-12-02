package webgpu

import (
	"testing"

	"github.com/rm4n0s/glutter/internal/gpu/explicit"
)

// fakeBuffer, fakeTexture and fakeSampler stand for the resources of a device: the cache keys them by identity.
type fakeBuffer struct{ explicit.Buffer }
type fakeTexture struct{ explicit.Texture }
type fakeSampler struct{ explicit.Sampler }

func TestGroupKeysNameTheEntriesByIdentity(t *testing.T) {
	b1, b2 := &fakeBuffer{}, &fakeBuffer{}
	tex, smp := &fakeTexture{}, &fakeSampler{}
	pipeA, pipeB := new(int), new(int)
	entries := func(b explicit.Buffer, offset, size int) []explicit.Binding {
		return []explicit.Binding{{Binding: 0, Buffer: b, Offset: offset, Size: size}, {Binding: 1, Texture: tex}, {Binding: 2, Sampler: smp}}
	}
	key := func(owner any, group int, e []explicit.Binding) groupCacheKey {
		t.Helper()
		k, ok := makeGroupKey(owner, group, e)
		if !ok {
			t.Fatalf("a group of %d entries is not kept", len(e))
		}
		return k
	}
	same := key(pipeA, 1, entries(b1, 0, 64))
	tests := []struct {
		name    string
		key     groupCacheKey
		matches bool
	}{
		{"the same entries", key(pipeA, 1, entries(b1, 0, 64)), true},
		{"another pipeline", key(pipeB, 1, entries(b1, 0, 64)), false},
		{"another group", key(pipeA, 2, entries(b1, 0, 64)), false},
		{"another buffer", key(pipeA, 1, entries(b2, 0, 64)), false},
		{"another offset", key(pipeA, 1, entries(b1, 256, 64)), false},
		{"another size", key(pipeA, 1, entries(b1, 0, 128)), false},
		{"fewer entries", key(pipeA, 1, entries(b1, 0, 64)[:2]), false},
		{"another binding number", key(pipeA, 1, []explicit.Binding{{Binding: 3, Buffer: b1, Size: 64}, {Binding: 1, Texture: tex}, {Binding: 2, Sampler: smp}}), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.key == same; got != tt.matches {
				t.Errorf("the keys match: %v, want %v", got, tt.matches)
			}
		})
	}
	if _, ok := makeGroupKey(pipeA, 0, make([]explicit.Binding, maxCachedBindings+1)); ok {
		t.Errorf("a group of %d entries is kept, want it made each time", maxCachedBindings+1)
	}
}

func TestTheGroupCacheForgetsWhatIsNotUsed(t *testing.T) {
	tests := []struct {
		name   string
		frames int
		kept   bool
	}{
		{"a group not used for keepFrames frames is kept", keepFrames, true},
		{"a group not used for longer is forgotten", keepFrames + 2*sweepEvery, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var c groupCache[string]
			pipe := new(int)
			used, unused := mustKey(t, pipe, 0), mustKey(t, pipe, 1)
			c.put(used, "used")
			c.put(unused, "unused")
			for f := 0; f < tt.frames; f++ {
				c.nextFrame()
				if v, ok := c.get(used); !ok || v != "used" {
					t.Fatalf("frame %d: the group used in every frame is %q, %v", f, v, ok)
				}
			}
			if _, ok := c.get(unused); ok != tt.kept {
				t.Errorf("after %d frames the unused group is kept: %v, want %v", tt.frames, ok, tt.kept)
			}
			c.forget()
			if _, ok := c.get(used); ok || len(c.m) != 0 {
				t.Error("forget keeps a group")
			}
		})
	}
}

func mustKey(t *testing.T, owner any, group int) groupCacheKey {
	t.Helper()
	k, ok := makeGroupKey(owner, group, []explicit.Binding{{Binding: 0}})
	if !ok {
		t.Fatal("a group of one entry is not kept")
	}
	return k
}
