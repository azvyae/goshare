package wificard

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// classNet is network adapters.
var classNet = windows.GUID{Data1: 0x4d36e972, Data2: 0xe325, Data3: 0x11ce, Data4: [8]byte{0xbf, 0xc1, 0x08, 0x00, 0x2b, 0xe1, 0x03, 0x18}}

// List is the Wi-Fi cards inside this computer.
func List() ([]Card, error) {
	set, err := windows.SetupDiGetClassDevsEx(&classNet, "PCI", 0, windows.DIGCF_PRESENT, 0, "")
	if err != nil {
		return nil, err
	}
	defer set.Close()
	var out []Card
	for i := 0; ; i++ {
		d, err := set.EnumDeviceInfo(i)
		if errors.Is(err, windows.ERROR_NO_MORE_ITEMS) {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		instance, err := set.DeviceInstanceID(d)
		if err != nil {
			continue
		}
		vendor, device, ok := parseInstance(instance)
		if !ok || !isWiFi(set, d) {
			continue
		}
		c := Card{Vendor: vendor, Device: device, Instance: instance, Driver: driverVersion(set, d)}
		for _, p := range []windows.SPDRP{windows.SPDRP_FRIENDLYNAME, windows.SPDRP_DEVICEDESC} {
			if v, err := set.DeviceRegistryProperty(d, p); err == nil && c.Name == "" {
				c.Name, _ = v.(string)
			}
		}
		out = append(out, c)
	}
}

// isWiFi goes by the class a card reports itself as: 0200 is Ethernet, 0280 is
// "other", which on a PC is Wi-Fi.
func isWiFi(set windows.DevInfo, d *windows.DevInfoData) bool {
	for _, p := range []windows.SPDRP{windows.SPDRP_HARDWAREID, windows.SPDRP_COMPATIBLEIDS} {
		v, err := set.DeviceRegistryProperty(d, p)
		ids, _ := v.([]string)
		if err == nil && slices.ContainsFunc(ids, func(id string) bool { return strings.Contains(strings.ToUpper(id), "CC_0280") }) {
			return true
		}
	}
	return false
}

func driverVersion(set windows.DevInfo, d *windows.DevInfoData) string {
	v, err := set.DeviceRegistryProperty(d, windows.SPDRP_DRIVER)
	path, _ := v.(string)
	if err != nil || path == "" {
		return ""
	}
	return text(`SYSTEM\CurrentControlSet\Control\Class\`+path, "DriverVersion")
}

func text(path, name string) string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	s, _, _ := k.GetStringValue(name)
	return s
}

func onOff(path, name string) string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
	if err != nil {
		return "unknown"
	}
	defer k.Close()
	switch n, _, err := k.GetIntegerValue(name); {
	case err != nil:
		return "unknown"
	case n == 0:
		return "off"
	}
	return "on"
}

// Details is what someone who wants to make AirDrop work here needs to know.
// It has no names, addresses or serial numbers in it.
func Details() string {
	var b strings.Builder
	v := windows.RtlGetVersion()
	fmt.Fprintf(&b, "Windows %d.%d build %d\n", v.MajorVersion, v.MinorVersion, v.BuildNumber)
	cards, err := List()
	if err != nil {
		fmt.Fprintf(&b, "Wi-Fi card: %v\n", err)
	}
	for _, c := range cards {
		hardware, _, _ := strings.Cut(strings.TrimPrefix(c.Instance, `PCI\`), `\`)
		fmt.Fprintf(&b, "Wi-Fi card: %s\n  %s, %s, driver %s\n", c.Name, c.ID(), hardware, c.Driver)
	}
	if err == nil && len(cards) == 0 {
		b.WriteString("Wi-Fi card: none inside this computer\n")
	}
	fmt.Fprintf(&b, "Secure Boot: %s\n", onOff(`SYSTEM\CurrentControlSet\Control\SecureBoot\State`, "UEFISecureBootEnabled"))
	fmt.Fprintf(&b, "Memory integrity: %s\n", onOff(`SYSTEM\CurrentControlSet\Control\DeviceGuard\Scenarios\HypervisorEnforcedCodeIntegrity`, "Enabled"))
	return b.String()
}
