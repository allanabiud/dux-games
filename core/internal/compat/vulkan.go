package compat

import (
	"os"
	"os/exec"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	vulkanCommand = "check-vulkan"
	vulkanTimeout = 10 * time.Second

	// What the DirectX layers of Proton ask for.
	neededVulkan      = 1<<22 | 3<<12
	instanceInfoType  = 1
	deviceTypeCPU     = 4
	maxDevices        = 16
	devicePropsBuffer = 4096 / 4
)

// MaybeCheckVulkanAndExit has to run before anything else in main. The check loads the graphics drivers, which stay
// in memory and can crash, so it gets a process of its own.
func MaybeCheckVulkanAndExit() {
	if len(os.Args) != 2 || os.Args[1] != vulkanCommand {
		return
	}
	if !findVulkan() {
		os.Exit(1)
	}
	os.Exit(0)
}

func vulkanCheck() func() bool {
	return sync.OnceValue(func() bool {
		cmd := exec.Command("/proc/self/exe", vulkanCommand)
		if cmd.Start() != nil {
			return false
		}
		stuck := time.AfterFunc(vulkanTimeout, func() { _ = cmd.Process.Kill() })
		defer stuck.Stop()
		return cmd.Wait() == nil
	})
}

// instanceInfo is a VkInstanceCreateInfo with everything but its type left empty.
type instanceInfo struct {
	kind uint32
	_    uintptr
	_    uint32
	_    uintptr
	_    uint32
	_    uintptr
	_    uint32
	_    uintptr
}

// findVulkan looks for a graphics card that is new enough. Drivers that draw on the processor don't count.
func findVulkan() bool {
	lib, err := purego.Dlopen("libvulkan.so.1", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return false
	}
	var (
		createInstance   func(info *instanceInfo, allocator uintptr, instance *uintptr) int32
		enumerateDevices func(instance uintptr, count *uint32, devices *uintptr) int32
		deviceProperties func(device uintptr, properties unsafe.Pointer)
	)
	purego.RegisterLibFunc(&createInstance, lib, "vkCreateInstance")
	purego.RegisterLibFunc(&enumerateDevices, lib, "vkEnumeratePhysicalDevices")
	purego.RegisterLibFunc(&deviceProperties, lib, "vkGetPhysicalDeviceProperties")

	var instance uintptr
	if createInstance(&instanceInfo{kind: instanceInfoType}, 0, &instance) != 0 {
		return false
	}
	var devices [maxDevices]uintptr
	count := uint32(maxDevices)
	if enumerateDevices(instance, &count, &devices[0]) < 0 {
		return false
	}
	for _, device := range devices[:count] {
		// Starts with apiVersion, driverVersion, vendorID, deviceID and deviceType.
		var properties [devicePropsBuffer]uint32
		deviceProperties(device, unsafe.Pointer(&properties))
		if properties[0] >= neededVulkan && properties[4] != deviceTypeCPU {
			return true
		}
	}
	return false
}
