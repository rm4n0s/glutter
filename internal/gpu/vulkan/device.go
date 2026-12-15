//go:build linux

package vulkan

import (
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/platform/linux/dl"
)

// Options are what Open takes.
//
// Flutter: no counterpart
type Options struct {
	// Logger gets the log of the backend, and the messages of the validation layer;
	// slog.Default() when nil.
	Logger *slog.Logger
	// LogStartup reports discovery timings to Logger.
	LogStartup bool
	// Getenv reads the environment (GLUTTER_VULKAN_LIBRARY, GLUTTER_VULKAN_DEVICE,
	// GLUTTER_VULKAN_VALIDATION); os.Getenv when nil.
	Getenv func(string) string
	// AllowCPU lets a device of type CPU (lavapipe) be used: the engine sets it when
	// Vulkan is asked for by name (SPEC §9.4).
	AllowCPU bool
	// Validation turns on the validation layer, as GLUTTER_VULKAN_VALIDATION=1 does.
	Validation bool
	// DenyKnownBad refuses a device whose driver is on the list that Flutter's Impeller keeps
	// (DriverInfo.IsKnownBadDriver): the engine sets it for `auto` on Android, so that GLES is used
	// instead (SPEC §24.4). Vulkan asked for by name leaves it off.
	DenyKnownBad bool
	// Surface, when its Kind is set, is the first window: the device is chosen among those
	// that can present to it, and has the swapchain extension. Without it the device draws
	// offscreen only.
	Surface gpu.SurfaceHandle
	// PipelineCache keeps the pipeline cache between runs (SPEC §9.7); none makes every pipeline from scratch.
	PipelineCache PipelineCache
}

// Device is a Vulkan device and its queue: an explicit.Device. It is used on the UI
// thread only.
//
// Flutter: no counterpart
type Device struct {
	inst   *instance
	f      *vkFuncs
	log    *slog.Logger
	phys   physicalDeviceH
	dev    deviceH
	queue  queueH
	family uint32
	info   physicalInfo
	limits explicit.Limits
	// features are the optional features of the device (Features).
	features explicit.Features
	// depthStencil is the Vulkan format that TextureFormatDepth24PlusStencil8 is made with: 24
	// bit depth and 8 bit stencil when the device draws into it, else a 32 bit float depth.
	depthStencil uint32
	alloc        *allocator
	arena        *arena
	closed       bool

	slots   [framesInFlight]frameSlot
	next    int      // the slot of the next frame
	last    int      // the slot most recently submitted, -1 before the first
	open    *encoder // the frame being recorded
	pending []func(cb commandBufferH)
	staging stagingRing
	modules map[moduleKey]shaderModuleH
	live    map[any]func() // what to destroy at Close: every resource that is not destroyed yet

	surfaces    map[gpu.SurfaceHandle]*surface // the surfaces of the windows that have a swapchain
	incremental bool                           // VK_KHR_incremental_present is enabled
	windows     bool                           // the device was made for windows: VK_KHR_swapchain is enabled
	pcache      pipelineCaching
	// independentBlend says that the device was made with the feature of that name: a pipeline
	// can give its color targets different blend states.
	independentBlend bool
}

var _ explicit.Device = (*Device)(nil)

// memory is the memoryBackend of the allocator, over the device.
type memory struct{ d *Device }

func (m memory) allocate(size uint64, typeIndex uint32) (deviceMemoryH, error) {
	a := m.d.arena
	defer a.rewind(a.mark())
	info := put(a, memoryAllocateInfo{sType: sTypeMemoryAllocateInfo, allocationSize: size, memoryTypeIndex: typeIndex})
	out := a.out()
	if err := check("vkAllocateMemory", m.d.f.allocateMemory(m.d.dev, info, 0, out)); err != nil {
		return 0, err
	}
	return u64(out), nil
}

func (m memory) mapAll(mem deviceMemoryH, size uint64) (uintptr, error) {
	a := m.d.arena
	defer a.rewind(a.mark())
	out := a.out()
	if err := check("vkMapMemory", m.d.f.mapMemory(m.d.dev, mem, 0, size, 0, out)); err != nil {
		return 0, err
	}
	return ptr(out), nil
}

func (m memory) free(mem deviceMemoryH) { m.d.f.freeMemory(m.d.dev, mem, 0) }

// Open loads Vulkan, makes the instance, chooses the physical device and makes the
// logical device and its queue (SPEC §9.4). It fails with:
//
//   - VulkanLoadFailed when libvulkan.so.1 cannot be loaded
//   - VulkanUnsupported when the loader, or every device, lacks the version, the
//     extensions or the features that Glutter needs
//   - VulkanNoDevice when there is no device that can be used
//   - GPUOutOfMemory when the driver is out of memory
//
// Flutter: no counterpart
func Open(o Options) (*Device, error) {
	start := time.Now()
	getenv := o.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	log := o.Logger
	if log == nil {
		log = slog.Default()
	}
	var trace startupTrace
	if o.LogStartup {
		trace.log = log
	}
	stage := trace.start()
	f, err := loadLibrary(getenv)
	trace.finish("Vulkan loader", stage)
	if err != nil {
		return nil, err
	}
	var extensions []string
	if o.Surface.Kind != gpu.SurfaceKindUnspecified {
		if extensions, err = surfaceExtensions(o.Surface.Kind); err != nil {
			return nil, err
		}
	}
	inst, err := newInstance(f, instanceOptions{
		Validation: o.Validation || getenv(validationEnvVar) == "1",
		Extensions: extensions, Logger: log,
	}, trace)
	if err != nil {
		return nil, err
	}
	d, err := openDevice(inst, chooseOpts{Selector: getenv(deviceEnvVar), AllowCPU: o.AllowCPU, DenyKnownBad: o.DenyKnownBad}, o.Surface, log, o.PipelineCache, trace)
	if err != nil {
		inst.destroy()
		return nil, err
	}
	d.pcache.opened = time.Since(start)
	return d, nil
}

// openDevice chooses a physical device and makes the logical one. With a surface, the
// device must be able to present to it.
func openDevice(inst *instance, opts chooseOpts, h gpu.SurfaceHandle, log *slog.Logger, store PipelineCache, trace startupTrace) (*Device, error) {
	a := &arena{}
	defer a.free()
	handles, infos, err := inst.physicalDevices(a, trace)
	if err != nil {
		return nil, err
	}
	var first *surface
	if h.Kind != gpu.SurfaceKindUnspecified {
		// A device that cannot be used whatever the window is (a CPU device, or one without the
		// extensions) is refused before the window is touched: a fallback to another renderer then
		// finds the window as it was.
		pre := opts
		pre.RequireSwapchain = true
		if _, _, err := chooseDevice(infos, pre); err != nil {
			return nil, err
		}
		stage := trace.start()
		surf, err := inst.createSurface(h)
		trace.finish("Vulkan surface", stage)
		if err != nil {
			return nil, err
		}
		first = &surface{handle: surf, key: h}
		defer func() {
			// The device keeps the surface when it was made; else it goes.
			if first != nil && first.handle != 0 {
				inst.f.destroySurface(inst.handle, first.handle, 0)
			}
		}()
		opts.RequireSwapchain = true
		opts.CanPresent = func(device, family int) bool {
			out := a.out()
			r := inst.f.getPhysicalDeviceSurfaceSupport(handles[device], uint32(family), first.handle, out)
			return r == resultSuccess && u32(out) != 0
		}
	}
	stage := trace.start()
	index, family, err := chooseDevice(infos, opts)
	trace.finish("Vulkan device choice and presentation checks", stage)
	if err != nil {
		return nil, err
	}
	info := infos[index]
	if opts.DenyKnownBad {
		if err := checkDriver(info); err != nil {
			return nil, err
		}
	}
	f := inst.f
	d := &Device{inst: inst, f: f, log: log, phys: handles[index], family: uint32(family), info: info,
		limits: explicit.DefaultLimits(), arena: &arena{}, last: -1,
		modules: map[moduleKey]shaderModuleH{}, live: map[any]func(){}, surfaces: map[gpu.SurfaceHandle]*surface{}}
	stage = trace.start()
	err = d.createDevice(a, h.Kind != gpu.SurfaceKindUnspecified)
	trace.finish("Vulkan logical device", stage)
	if err != nil {
		return nil, err
	}
	if first != nil {
		d.surfaces[h] = first
		first = nil // the device owns it now
	}
	out := a.out()
	f.getDeviceQueue(d.dev, d.family, 0, out)
	d.queue = ptr(out)

	var props physicalDeviceMemoryProperties
	mem := a.alloc(uintptr(sizeofMemoryProperties), 8)
	f.getPhysicalDeviceMemoryProps(d.phys, mem)
	props = *(*physicalDeviceMemoryProperties)(dl.Pointer(mem))
	d.alloc = newAllocator(memory{d}, newMemoryProps(props))

	d.queryFormats(a)
	d.queryTimestamps()

	if err := d.initFrames(); err != nil {
		d.Close() //nolint:errcheck // the error that matters is the one being returned
		return nil, err
	}
	stage = trace.start()
	d.initPipelineCache(store)
	trace.finish("Vulkan pipeline cache", stage)
	log.Info("Vulkan device", "device", d.Description(), "api", versionString(info.APIVersion), "queue_family", family)
	return d, nil
}

// formatFeatures returns the features of a format with optimal tiling.
func (d *Device) formatFeatures(a *arena, format uint32) uint32 {
	defer a.rewind(a.mark())
	out := a.alloc(unsafeSizeof[formatProperties](), 8)
	d.f.getPhysicalDeviceFormatProps(d.phys, format, out)
	return (*formatProperties)(dl.Pointer(out)).optimalTilingFeatures
}

// queryFormats finds the optional features of the formats: whether float32 textures can be
// filtered, and the format of the depth buffer with a stencil.
func (d *Device) queryFormats(a *arena) {
	d.features.Float32Filterable = d.formatFeatures(a, formatRGBA32Sfloat)&formatFeatureSampleFilter != 0 &&
		d.formatFeatures(a, formatR32Sfloat)&formatFeatureSampleFilter != 0
	d.depthStencil = formatD24UnormS8Uint
	if d.formatFeatures(a, formatD24UnormS8Uint)&formatFeatureDepthStencil == 0 {
		d.depthStencil = formatD32SfloatS8Uint
	}
}

// queryTimestamps finds whether the queue can write timestamps (Features.TimestampQuery) and how
// long a tick is. Without synchronization 2 there would be no vkCmdWriteTimestamp2, but the
// device needs it anyway.
func (d *Device) queryTimestamps() {
	if int(d.family) >= len(d.info.TimestampValidBits) || d.info.TimestampValidBits[d.family] == 0 ||
		!d.info.TimestampComputeAndGraphics || d.info.TimestampPeriod <= 0 {
		return
	}
	d.features.TimestampQuery = true
	d.features.TimestampPeriod = float64(d.info.TimestampPeriod)
}

// featureIndependentBlend is the index of independentBlend among the VkBool32 of
// VkPhysicalDeviceFeatures.
const featureIndependentBlend = 3

// The indices of fullDrawIndexUint32 and drawIndirectFirstInstance among the same.
const (
	featureFullDrawIndexUint32       = 1
	featureDrawIndirectFirstInstance = 10
)

// features2Bool reads the VkBool32 at the index of the features of a VkPhysicalDeviceFeatures2.
func features2Bool(f *physicalDeviceFeatures2, index int) bool {
	return f.features[index*4] != 0 || f.features[index*4+1] != 0 || f.features[index*4+2] != 0 || f.features[index*4+3] != 0
}

// setFeatures2Bool sets the VkBool32 at the index to VK_TRUE.
func setFeatures2Bool(f *physicalDeviceFeatures2, index int) { f.features[index*4] = 1 }

// Features implements explicit.Device.
func (d *Device) Features() explicit.Features { return explicit.WithCoreFeatures(d.features) }

// physicalDevices lists the physical devices with what the choice needs to know.
func (i *instance) physicalDevices(a *arena, trace startupTrace) ([]physicalDeviceH, []physicalInfo, error) {
	f := i.f
	stage := trace.start()
	count := a.out()
	if err := check("vkEnumeratePhysicalDevices", f.enumeratePhysicalDevices(i.handle, count, 0)); err != nil {
		trace.finish("Vulkan physical device enumeration", stage)
		return nil, nil, err
	}
	n := int(u32(count))
	list := a.alloc(uintptr(n)*8, 8)
	r := f.enumeratePhysicalDevices(i.handle, count, list)
	trace.finish("Vulkan physical device enumeration", stage)
	if r != resultSuccess && r != resultIncomplete {
		return nil, nil, vkError("vkEnumeratePhysicalDevices", r)
	}
	handles := readSlice[physicalDeviceH](list, int(u32(count)))
	infos := make([]physicalInfo, len(handles))
	stage = trace.start()
	for idx, h := range handles {
		infos[idx], _ = i.describe(a, idx, h)
	}
	trace.finish("Vulkan physical device properties", stage)
	return handles, infos, nil
}

// describe asks a physical device for its properties, queues, extensions and the two
// features. A device that cannot be asked gets the zero info for what failed, which
// the choice rejects.
func (i *instance) describe(a *arena, index int, h physicalDeviceH) (physicalInfo, error) {
	defer a.rewind(a.mark())
	f := i.f
	pp := a.alloc(unsafeSizeof[physicalDeviceProperties](), 8)
	f.getPhysicalDeviceProperties(h, pp)
	props := *(*physicalDeviceProperties)(dl.Pointer(pp))
	info := physicalInfo{
		Index: index, Name: cName(props.deviceName[:]), Type: props.deviceType,
		VendorID: props.vendorID, DeviceID: props.deviceID, DriverVersion: props.driverVersion,
		PipelineCacheUUID:   props.pipelineCacheUUID,
		APIVersion:          min(props.apiVersion, i.version),
		MaxImageDimension2D: props.limits.maxImageDimension2D,
		Extensions:          map[string]bool{},

		TimestampComputeAndGraphics: props.limits.timestampComputeAndGraphics != 0,
		TimestampPeriod:             props.limits.timestampPeriod,
	}

	count := a.out()
	f.getPhysicalDeviceQueueFamilyProps(h, count, 0)
	qn := int(u32(count))
	qp := a.alloc(uintptr(qn)*unsafeSizeof[queueFamilyProperties](), 8)
	f.getPhysicalDeviceQueueFamilyProps(h, count, qp)
	for _, q := range readSlice[queueFamilyProperties](qp, int(u32(count))) {
		info.QueueFlags = append(info.QueueFlags, q.queueFlags)
		info.TimestampValidBits = append(info.TimestampValidBits, q.timestampValidBits)
	}

	if r := f.enumerateDeviceExtensionProps(h, 0, count, 0); r != resultSuccess {
		return info, vkError("vkEnumerateDeviceExtensionProperties", r)
	}
	en := int(u32(count))
	ep := a.alloc(uintptr(en)*sizeofExtensionProperties, 8)
	if r := f.enumerateDeviceExtensionProps(h, 0, count, ep); r != resultSuccess && r != resultIncomplete {
		return info, vkError("vkEnumerateDeviceExtensionProperties", r)
	}
	for _, e := range readSlice[extensionProperties](ep, int(u32(count))) {
		info.Extensions[cName(e.extensionName[:])] = true
	}

	// The feature structs may be chained only when the version or the extension has
	// them.
	hasDR := info.APIVersion >= apiVersion13 || info.Extensions[extDynamicRendering]
	hasS2 := info.APIVersion >= apiVersion13 || info.Extensions[extSynchronization2]
	var dr, s2 uintptr
	var chain uintptr
	if hasS2 {
		s2 = put(a, physicalDeviceSynchronization2Features{sType: sTypePhysicalDeviceSynchronization2, pNext: chain})
		chain = s2
	}
	if hasDR {
		dr = put(a, physicalDeviceDynamicRenderingFeatures{sType: sTypePhysicalDeviceDynamicRendering, pNext: chain})
		chain = dr
	}
	f2 := put(a, physicalDeviceFeatures2{sType: sTypePhysicalDeviceFeatures2, pNext: chain})
	f.getPhysicalDeviceFeatures2(h, f2)
	info.IndependentBlend = features2Bool((*physicalDeviceFeatures2)(dl.Pointer(f2)), featureIndependentBlend)
	info.FullDrawIndexUint32 = features2Bool((*physicalDeviceFeatures2)(dl.Pointer(f2)), featureFullDrawIndexUint32)
	info.DrawIndirectFirstInstance = features2Bool((*physicalDeviceFeatures2)(dl.Pointer(f2)), featureDrawIndirectFirstInstance)
	if hasDR {
		info.DynamicRendering = (*physicalDeviceDynamicRenderingFeatures)(dl.Pointer(dr)).dynamicRendering != 0
	}
	if hasS2 {
		info.Synchronization2 = (*physicalDeviceSynchronization2Features)(dl.Pointer(s2)).synchronization2 != 0
	}
	return info, nil
}

// createDevice makes the VkDevice with one queue, dynamic rendering and
// synchronization 2. Below Vulkan 1.3 the two come as extensions, with what
// VK_KHR_dynamic_rendering depends on.
func (d *Device) createDevice(a *arena, windows bool) error {
	var extensions []string
	if d.info.APIVersion < apiVersion13 {
		extensions = append(extensions, extDynamicRendering, extSynchronization2)
		if d.info.APIVersion < 0x00402000 { // before Vulkan 1.2 the dependencies are extensions too
			for _, dep := range extensionDependencies {
				if d.info.Extensions[dep] {
					extensions = append(extensions, dep)
				}
			}
		}
	}
	if windows {
		d.windows = true
		extensions = append(extensions, extSwapchain)
		if d.info.Extensions[extIncrementalPresent] {
			extensions = append(extensions, extIncrementalPresent)
			d.incremental = true
		}
	}
	s2 := put(a, physicalDeviceSynchronization2Features{sType: sTypePhysicalDeviceSynchronization2, synchronization2: 1})
	dr := put(a, physicalDeviceDynamicRenderingFeatures{sType: sTypePhysicalDeviceDynamicRendering, pNext: s2, dynamicRendering: 1})
	f2 := physicalDeviceFeatures2{sType: sTypePhysicalDeviceFeatures2, pNext: dr}
	if d.info.IndependentBlend {
		setFeatures2Bool(&f2, featureIndependentBlend)
		d.independentBlend = true
	}
	if d.info.FullDrawIndexUint32 {
		setFeatures2Bool(&f2, featureFullDrawIndexUint32)
	}
	if d.info.DrawIndirectFirstInstance {
		setFeatures2Bool(&f2, featureDrawIndirectFirstInstance)
	}
	chain := put(a, f2)
	priority := put(a, float32(1))
	queue := put(a, deviceQueueCreateInfo{sType: sTypeDeviceQueueCreateInfo, queueFamilyIndex: d.family, queueCount: 1, pQueuePriorities: priority})
	info := put(a, deviceCreateInfo{
		sType: sTypeDeviceCreateInfo, pNext: chain,
		queueCreateInfoCount: 1, pQueueCreateInfos: queue,
		enabledExtensionCount: uint32(len(extensions)), ppEnabledExtensionNames: a.cstrings(extensions),
	})
	out := a.out()
	if err := check("vkCreateDevice", d.f.createDevice(d.phys, info, 0, out)); err != nil {
		return err
	}
	d.dev = ptr(out)
	if err := d.f.bindDevice(d.dev); err != nil {
		d.f.destroyDevice(d.dev, 0)
		d.dev = 0
		return err
	}
	return nil
}

// Description names the backend and the device: "vulkan: Intel(R) Graphics (ADL GT2)".
//
// Flutter: no counterpart
func (d *Device) Description() string { return "vulkan: " + d.info.Name }

// DeviceName is the name of the physical device.
//
// Flutter: no counterpart
func (d *Device) DeviceName() string { return d.info.Name }

// ValidationErrors returns the errors that the validation layer reported so far, when
// validation is on.
//
// Flutter: no counterpart
func (d *Device) ValidationErrors() []string { return d.inst.validationErrors() }

// Limits implements explicit.Device.
func (d *Device) Limits() explicit.Limits { return d.limits }

// Close waits for the GPU, destroys everything that was made with the device and the
// instance. It can be called twice.
//
// Flutter: no counterpart
func (d *Device) Close() error {
	if d.closed {
		return nil
	}
	d.closed = true
	if d.dev != 0 {
		_ = d.f.deviceWaitIdle(d.dev)
		d.SavePipelineCache()
		if d.pcache.handle != 0 {
			d.f.destroyPipelineCache(d.dev, d.pcache.handle, 0)
			d.pcache.handle = 0
		}
		for i := range d.slots {
			d.slots[i].runDeferred()
		}
		for _, destroy := range d.live {
			destroy()
		}
		d.live = nil
		for _, s := range d.surfaces {
			d.destroySurface(s)
		}
		d.destroyFrames()
		for _, m := range d.modules {
			d.f.destroyShaderModule(d.dev, m, 0)
		}
		d.staging.destroy(d)
		d.alloc.close()
		d.f.destroyDevice(d.dev, 0)
		d.dev = 0
	}
	d.arena.free()
	d.inst.destroy()
	return nil
}

// versionString formats a Vulkan version as "1.3.0".
func versionString(v uint32) string {
	return fmt.Sprintf("%d.%d.%d", v>>22, (v>>12)&0x3FF, v&0xFFF)
}
