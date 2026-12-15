//go:build linux

package vulkan

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/platform/linux/dl"
)

func TestVulkanEnumeratesInstanceExtensionsOnlyForDiagnostics(t *testing.T) {
	const missing = "VK_KHR_xlib_surface"
	for _, tc := range []struct {
		name          string
		result        int32
		extensions    []string
		wantCalls     []string
		wantRoute     string
		wantExtension string
	}{
		{
			name: "successful creation", result: resultSuccess,
			extensions: []string{"VK_KHR_surface"}, wantCalls: []string{"create instance"},
		},
		{
			name: "missing extension", result: resultErrorExtNotPres,
			extensions: []string{"VK_KHR_surface", missing},
			wantCalls:  []string{"create instance", "count extensions", "read extensions"},
			wantRoute:  "newInstance." + tagVulkanUnsupported, wantExtension: missing,
		},
		{
			name: "extension listed but rejected by the loader", result: resultErrorExtNotPres,
			extensions: []string{"VK_KHR_surface"},
			wantCalls:  []string{"create instance", "count extensions", "read extensions"},
			wantRoute:  "newInstance->check->vkError." + tagVulkanCallFailed,
		},
		{
			name: "unrelated creation error", result: resultErrorInitFailed,
			extensions: []string{"VK_KHR_surface"},
			wantCalls:  []string{"create instance"}, wantRoute: "newInstance->check->vkError." + tagVulkanCallFailed,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const handle = 42
			var calls []string
			f := &vkFuncs{
				// These addresses are bound but never invoked by this fake.
				getInstanceProcAddr: func(_, _ uintptr) uintptr { return 0x1000 },
				enumerateInstanceVersion: func(out uintptr) int32 {
					*(*uint32)(dl.Pointer(out)) = apiVersion13
					return resultSuccess
				},
				enumerateInstanceExtensionProps: func(layer, count, props uintptr) int32 {
					if layer != 0 {
						t.Errorf("enumerated extensions for layer %#x, want global extensions", layer)
					}
					*(*uint32)(dl.Pointer(count)) = 1
					if props == 0 {
						calls = append(calls, "count extensions")
					} else {
						calls = append(calls, "read extensions")
						copy((*extensionProperties)(dl.Pointer(props)).extensionName[:], "VK_KHR_surface")
					}
					return resultSuccess
				},
				createInstance: func(info, _, out uintptr) int32 {
					calls = append(calls, "create instance")
					create := (*instanceCreateInfo)(dl.Pointer(info))
					var names []string
					for _, name := range readSlice[uintptr](create.ppEnabledExtensionNames, int(create.enabledExtensionCount)) {
						names = append(names, dl.GoString(name))
					}
					if !slices.Equal(names, tc.extensions) {
						t.Errorf("extensions sent to Vulkan = %v, want %v", names, tc.extensions)
					}
					if tc.result == resultSuccess {
						*(*instanceH)(dl.Pointer(out)) = handle
					}
					return tc.result
				},
			}
			var out bytes.Buffer
			trace := startupTrace{log: slog.New(slog.NewTextHandler(&out, nil))}
			inst, err := newInstance(f, instanceOptions{Extensions: tc.extensions}, trace)
			if tc.wantRoute == "" {
				if err != nil || inst == nil || inst.handle != handle {
					t.Fatalf("expected fake instance %d, got %v (%v)", handle, inst, err)
				}
			} else {
				appErr, ok := errors.FromError(err)
				if !ok {
					t.Fatalf("expected tagged error, got %T (%v)", err, err)
				}
				if !appErr.HasRoute(tc.wantRoute) {
					t.Errorf("error route = %s, want %s", appErr.Route(), tc.wantRoute)
				}
				if tc.wantExtension != "" && appErr.Metadata["extension"] != tc.wantExtension {
					t.Errorf("missing extension = %v, want %s", appErr.Metadata["extension"], tc.wantExtension)
				}
			}
			if !slices.Equal(calls, tc.wantCalls) {
				t.Errorf("loader calls = %v, want %v", calls, tc.wantCalls)
			}
			logged := strings.Contains(out.String(), `stage="Vulkan instance extensions"`)
			if logged != (tc.result == resultErrorExtNotPres) {
				t.Errorf("unexpected extension timing in %s", out.String())
			}
		})
	}
}

func TestVulkanEnumeratesPhysicalDevicesOnce(t *testing.T) {
	for _, tc := range []struct {
		name string
		log  bool
	}{
		{name: "without timing logs"},
		{name: "with timing logs", log: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const first, second = 17, 29
			var calls []bool
			var described []physicalDeviceH
			f := &vkFuncs{
				enumeratePhysicalDevices: func(_ uintptr, count, devices uintptr) int32 {
					calls = append(calls, devices != 0)
					*(*uint32)(dl.Pointer(count)) = 2
					if devices != 0 {
						*(*[2]physicalDeviceH)(dl.Pointer(devices)) = [2]physicalDeviceH{first, second}
					}
					return resultSuccess
				},
				getPhysicalDeviceProperties: func(device, props uintptr) {
					described = append(described, device)
					(*physicalDeviceProperties)(dl.Pointer(props)).apiVersion = apiVersion13
				},
				getPhysicalDeviceQueueFamilyProps: func(_ uintptr, count, _ uintptr) {
					*(*uint32)(dl.Pointer(count)) = 0
				},
				enumerateDeviceExtensionProps: func(_, _, count, _ uintptr) int32 {
					*(*uint32)(dl.Pointer(count)) = 0
					return resultSuccess
				},
				getPhysicalDeviceFeatures2: func(_, _ uintptr) {},
			}
			var out bytes.Buffer
			var trace startupTrace
			if tc.log {
				trace.log = slog.New(slog.NewTextHandler(&out, nil))
			}
			inst := &instance{f: f, version: apiVersion13}
			a := &arena{}
			defer a.free()
			handles, infos, err := inst.physicalDevices(a, trace)
			if err != nil {
				t.Fatal(err)
			}
			wantHandles := []physicalDeviceH{first, second}
			if !slices.Equal(handles, wantHandles) || !slices.Equal(described, wantHandles) {
				t.Errorf("handles %v described %v, want both in order %v", handles, described, wantHandles)
			}
			if len(infos) != 2 || infos[0].Index != 0 || infos[1].Index != 1 {
				t.Errorf("device indexes do not preserve loader order: %+v", infos)
			}
			if !slices.Equal(calls, []bool{false, true}) {
				t.Errorf("physical device calls with output storage were %v, want one count and one data call", calls)
			}
			if tc.log {
				for _, stage := range []string{"Vulkan physical device enumeration", "Vulkan physical device properties"} {
					if !strings.Contains(out.String(), stage) {
						t.Errorf("timing %q missing from %s", stage, out.String())
					}
				}
			} else if out.Len() != 0 {
				t.Errorf("with timing disabled, logs = %s", out.String())
			}
		})
	}
}

func TestVulkanDestroysTheFirstSurfaceWhenDeviceCreationFails(t *testing.T) {
	const surfaceHandle = 51
	var calls []string
	f := &vkFuncs{
		enumeratePhysicalDevices: func(_ uintptr, count, devices uintptr) int32 {
			*(*uint32)(dl.Pointer(count)) = 1
			if devices != 0 {
				*(*physicalDeviceH)(dl.Pointer(devices)) = 17
			}
			return resultSuccess
		},
		getPhysicalDeviceProperties: func(_, props uintptr) {
			p := (*physicalDeviceProperties)(dl.Pointer(props))
			p.apiVersion = apiVersion13
			p.deviceType = deviceTypeIntegrated
			p.limits.maxImageDimension2D = minImageDimension2D
		},
		getPhysicalDeviceQueueFamilyProps: func(_ uintptr, count, props uintptr) {
			*(*uint32)(dl.Pointer(count)) = 1
			if props != 0 {
				(*queueFamilyProperties)(dl.Pointer(props)).queueFlags = queueGraphics
			}
		},
		enumerateDeviceExtensionProps: func(_, _, count, props uintptr) int32 {
			*(*uint32)(dl.Pointer(count)) = 1
			if props != 0 {
				copy((*extensionProperties)(dl.Pointer(props)).extensionName[:], extSwapchain)
			}
			return resultSuccess
		},
		getPhysicalDeviceFeatures2: func(_, features uintptr) {
			f2 := (*physicalDeviceFeatures2)(dl.Pointer(features))
			dr := (*physicalDeviceDynamicRenderingFeatures)(dl.Pointer(f2.pNext))
			dr.dynamicRendering = 1
			(*physicalDeviceSynchronization2Features)(dl.Pointer(dr.pNext)).synchronization2 = 1
		},
		createXlibSurface: func(_, _, _, out uintptr) int32 {
			calls = append(calls, "create surface")
			*(*surfaceH)(dl.Pointer(out)) = surfaceHandle
			return resultSuccess
		},
		getPhysicalDeviceSurfaceSupport: func(_ uintptr, _ uint32, surface uint64, out uintptr) int32 {
			calls = append(calls, "check presentation")
			if surface != surfaceHandle {
				t.Errorf("presentation surface = %d, want %d", surface, surfaceHandle)
			}
			*(*uint32)(dl.Pointer(out)) = 1
			return resultSuccess
		},
		createDevice: func(_, _, _, _ uintptr) int32 {
			calls = append(calls, "create device")
			return resultErrorInitFailed
		},
		destroySurface: func(_ uintptr, surface uint64, _ uintptr) {
			calls = append(calls, "destroy surface")
			if surface != surfaceHandle {
				t.Errorf("destroyed surface %d, want %d", surface, surfaceHandle)
			}
		},
	}
	inst := &instance{f: f, handle: 42, version: apiVersion13}
	h := gpu.SurfaceHandle{Kind: gpu.SurfaceKindX11, Display: 1, Surface: 2}
	d, err := openDevice(inst, chooseOpts{}, h, slog.Default(), nil, startupTrace{})
	appErr, ok := errors.FromError(err)
	if d != nil || !ok {
		t.Fatalf("expected tagged device creation failure, got %v (%v)", d, err)
	}
	if !appErr.HasRoute("openDevice->Device.createDevice->check->vkError." + tagVulkanCallFailed) {
		t.Errorf("device creation error route = %s", appErr.Route())
	}
	want := []string{"create surface", "check presentation", "create device", "destroy surface"}
	if !slices.Equal(calls, want) {
		t.Errorf("Vulkan calls = %v, want %v", calls, want)
	}
}
