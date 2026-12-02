package webgpu

import "strings"

// softwareAdapters are the parts of an adapter's description (lower case) that name an adapter that draws on the
// CPU: Google's SwiftShader (Chromium's fallback adapter), Mesa's llvmpipe and softpipe (OpenGL on the CPU), and
// lavapipe (Vulkan on the CPU). It is the list of internal/gpu/gles's softwareRenderers with lavapipe, which a
// WebGPU adapter on Vulkan can be, and without the names that only OpenGL gives (swrast, "software rasterizer").
// The check is a table so that an adapter that is not on it is added with one line (SPEC §9.6, step 67.10).
var softwareAdapters = []string{"swiftshader", "llvmpipe", "lavapipe", "softpipe"}

// SoftwareAdapter says whether a WebGPU adapter draws on the CPU: the browser says so (fallback, its
// GPUAdapterInfo.isFallbackAdapter), or its description (the adapter's vendor, architecture, device and
// description, as Acquire's script joins them) names a software adapter, for a browser that sets no flag.
// Chrome on Linux with only "Unsafe WebGPU" switched on gives SwiftShader, which draws a frame of the
// gpu-triangle example in seconds; auto does not keep such an adapter (Options.AllowSoftware).
//
// Flutter: no counterpart
func SoftwareAdapter(description string, fallback bool) bool {
	if fallback {
		return true
	}
	name := strings.ToLower(description)
	for _, s := range softwareAdapters {
		if strings.Contains(name, s) {
			return true
		}
	}
	return false
}
