package webgpu

import "testing"

func TestSoftwareAdapter(t *testing.T) {
	tests := []struct {
		name        string
		description string
		fallback    bool
		want        bool
	}{
		{"SwiftShader, as Chromium describes it", "google swiftshader", false, true},
		{"SwiftShader in capitals", "Google SwiftShader Device (Subzero)", false, true},
		{"llvmpipe", "mesa LLVMPIPE (LLVM 19.1.0, 256 bits)", false, true},
		{"lavapipe", "Mesa Lavapipe", false, true},
		{"softpipe", "SoftPipe", false, true},
		{"a GPU", "amd rdna-3 AMD Radeon RX 7600 (RADV NAVI33)", false, false},
		{"a GPU that the browser calls a fallback", "amd rdna-3", true, true},
		{"the flag alone", "", true, true},
		{"no description and no flag", "", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SoftwareAdapter(tt.description, tt.fallback); got != tt.want {
				t.Errorf("SoftwareAdapter(%q, %v) = %v, want %v", tt.description, tt.fallback, got, tt.want)
			}
		})
	}
}
