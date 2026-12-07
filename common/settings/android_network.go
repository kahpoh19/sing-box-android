package settings

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"regexp"
	"slices"
	"strings"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
)

type AndroidNetworkState struct {
	InterfaceName string
	Type          C.InterfaceType
	WIFI          adapter.WIFIState
}

var (
	androidNetworkRecord = regexp.MustCompile(`^NetworkAgentInfo(?:\{.*?\bnetwork\{([0-9]+)\}| \[.*? - ([0-9]+)\])`)
	androidWIFIInfo      = regexp.MustCompile(`^(.+?), BSSID: ([^,]*), MAC: `)
)

func ReadAndroidNetworkState(ctx context.Context, interfaceName string) (AndroidNetworkState, error) {
	output, err := exec.CommandContext(ctx, "/system/bin/dumpsys", "connectivity", "--short").Output()
	if err != nil {
		return AndroidNetworkState{}, fmt.Errorf("dumpsys connectivity: %w", err)
	}
	state, err := parseAndroidConnectivity(string(output), interfaceName)
	if err != nil || state.InterfaceName == "" || state.Type != C.InterfaceTypeWIFI ||
		(state.WIFI.SSID != "" && state.WIFI.BSSID != "") {
		return state, err
	}
	// Some Android builds omit WifiInfo from NetworkCapabilities.
	output, err = exec.CommandContext(ctx, "/system/bin/cmd", "wifi", "status").Output()
	if err == nil {
		wifi := parseAndroidWIFIStatus(string(output))
		if wifi != (adapter.WIFIState{}) && (state.WIFI.SSID == "" || state.WIFI.SSID == wifi.SSID) {
			state.WIFI = wifi
		}
	}
	return state, nil
}

func parseAndroidConnectivity(output, interfaceName string) (AndroidNetworkState, error) {
	var activeNetwork string
	var inNetworks bool
	for rawLine := range strings.Lines(output) {
		line := strings.TrimSpace(rawLine)
		if value, found := strings.CutPrefix(line, "Active default network:"); found {
			activeNetwork = strings.TrimSpace(value)
			if interfaceName == "" && activeNetwork == "none" {
				return AndroidNetworkState{}, nil
			}
		}
		if line == "Current Networks:" {
			inNetworks = true
			continue
		}
		if !inNetworks {
			continue
		}
		if line == "Network Requests:" || line == "Status for known UIDs:" {
			break
		}
		header := androidNetworkRecord.FindStringSubmatch(line)
		if header == nil {
			continue
		}
		if interfaceName == "" && (activeNetwork == "" || (header[1] != activeNetwork && header[2] != activeNetwork)) {
			continue
		}
		link, capabilities, found := strings.Cut(line, " nc{")
		if !found {
			continue
		}
		name := androidDumpValue(link, "InterfaceName: ")
		if name == "" || (interfaceName != "" && interfaceName != name) {
			continue
		}
		transports := androidDumpValue(capabilities, "Transports: ")
		if transports == "" {
			continue
		}
		state := AndroidNetworkState{InterfaceName: name, Type: androidTransportType(transports)}
		if state.Type == C.InterfaceTypeWIFI {
			if _, info, hasInfo := strings.Cut(capabilities, " TransportInfo: <SSID: "); hasInfo {
				state.WIFI = parseAndroidWIFIInfo(info)
			}
		}
		return state, nil
	}
	if inNetworks && interfaceName != "" {
		return AndroidNetworkState{}, nil
	}
	return AndroidNetworkState{}, errors.New("default network missing from connectivity dump")
}

func androidDumpValue(line, label string) string {
	_, suffix, found := strings.Cut(line, label)
	if !found {
		return ""
	}
	end := strings.IndexAny(suffix, " \t\r\n,}]")
	if end >= 0 {
		return suffix[:end]
	}
	return suffix
}

func androidTransportType(value string) C.InterfaceType {
	transports := strings.Split(value, "|")
	switch {
	case slices.Contains(transports, "VPN"):
		return C.InterfaceTypeOther
	case slices.Contains(transports, "WIFI"):
		return C.InterfaceTypeWIFI
	case slices.Contains(transports, "CELLULAR"):
		return C.InterfaceTypeCellular
	case slices.Contains(transports, "ETHERNET"):
		return C.InterfaceTypeEthernet
	default:
		return C.InterfaceTypeOther
	}
}

func parseAndroidWIFIInfo(info string) adapter.WIFIState {
	fields := androidWIFIInfo.FindStringSubmatch(info)
	if fields == nil {
		return adapter.WIFIState{}
	}
	ssid, bssid := fields[1], fields[2]
	if len(ssid) >= 2 && strings.HasPrefix(ssid, "\"") && strings.HasSuffix(ssid, "\"") {
		ssid = ssid[1 : len(ssid)-1]
	}
	if ssid == "<unknown ssid>" || ssid == "<none>" {
		ssid = ""
	}
	hardwareAddress, err := net.ParseMAC(bssid)
	if err != nil || len(hardwareAddress) != 6 || bssid == "02:00:00:00:00:00" {
		bssid = ""
	}
	return adapter.WIFIState{SSID: ssid, BSSID: bssid}
}

func parseAndroidWIFIStatus(output string) adapter.WIFIState {
	var wifi adapter.WIFIState
	var seen bool
	for line := range strings.Lines(output) {
		info, found := strings.CutPrefix(strings.TrimSpace(line), "WifiInfo: SSID: ")
		if !found {
			continue
		}
		if seen {
			// The fallback is only unambiguous when a single Wi-Fi is connected.
			return adapter.WIFIState{}
		}
		seen = true
		wifi = parseAndroidWIFIInfo(info)
	}
	return wifi
}
