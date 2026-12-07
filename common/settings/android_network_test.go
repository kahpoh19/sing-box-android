package settings

import (
	"strings"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
)

func TestParseAndroidConnectivity(t *testing.T) {
	const records = `Current Networks:
  NetworkAgentInfo{network{100}  handle{1}  lp{{InterfaceName: wlan0 Routes: []}}  nc{[ Transports: WIFI Capabilities: INTERNET TransportInfo: <SSID: "Campus Wi-Fi", BSSID: 12:34:56:78:90:ab, MAC: 12:34:56:78:00:00>]}
  NetworkAgentInfo{network{101}  handle{2}  lp{{InterfaceName: rmnet_data1 Routes: []}}  nc{[ Transports: CELLULAR Capabilities: INTERNET ]}
  NetworkAgentInfo{network{102}  handle{3}  lp{{InterfaceName: tun0 Routes: []}}  nc{[ Transports: WIFI|VPN Capabilities: INTERNET ]}
  NetworkAgentInfo{ ni{[type: Ethernet[]]}  network{103}  lp{{InterfaceName: eth0}}  nc{[ Transports: ETHERNET Capabilities: INTERNET ]}
  NetworkAgentInfo [MOBILE (LTE) - 104] lp{{InterfaceName: rmnet0}} nc{[ Transports: CELLULAR ]}
Network Requests:
  NetworkRequest [ LISTEN id=199, [ Transports: WIFI ] ]
`
	wifi := AndroidNetworkState{InterfaceName: "wlan0", Type: C.InterfaceTypeWIFI, WIFI: adapter.WIFIState{SSID: "Campus Wi-Fi", BSSID: "12:34:56:78:90:ab"}}
	tests := []struct {
		name, active, bound string
		want                AndroidNetworkState
		wantError           bool
	}{
		{name: "Wi-Fi is active", active: "100", want: wifi},
		{name: "cellular is active while Wi-Fi is still connected", active: "101", want: AndroidNetworkState{InterfaceName: "rmnet_data1", Type: C.InterfaceTypeCellular}},
		{name: "VPN does not inherit a Wi-Fi SSID", active: "102", want: AndroidNetworkState{InterfaceName: "tun0", Type: C.InterfaceTypeOther}},
		{name: "old NetworkAgentInfo layout", active: "103", want: AndroidNetworkState{InterfaceName: "eth0", Type: C.InterfaceTypeEthernet}},
		{name: "legacy bracketed layout", active: "104", want: AndroidNetworkState{InterfaceName: "rmnet0", Type: C.InterfaceTypeCellular}},
		{name: "explicit interface", active: "101", bound: "wlan0", want: wifi},
		{name: "no default network", active: "none"},
		{name: "no configured interface", active: "100", bound: "wlan1"},
		{name: "missing active network record", active: "199", wantError: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndroidConnectivity("Active default network: "+tt.active+"\n\n"+records, tt.bound)
			if (err != nil) != tt.wantError || got != tt.want {
				t.Fatalf("got %+v, error %v, want %+v, error %v", got, err, tt.want, tt.wantError)
			}
		})
	}
	if _, err := parseAndroidConnectivity("Permission Denial: can't dump ConnectivityService", ""); err == nil {
		t.Fatal("expected an error for permission denial")
	}
}

func TestParseAndroidWIFIStatus(t *testing.T) {
	const single = `Wifi is enabled
Wifi is connected to "校园网, 访客"
WifiInfo: SSID: "校园网, 访客", BSSID: 12:34:56:78:90:ab, MAC: <none>
`
	want := adapter.WIFIState{SSID: "校园网, 访客", BSSID: "12:34:56:78:90:ab"}
	if got := parseAndroidWIFIStatus(single); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	ambiguous := single + strings.ReplaceAll(single, "校园网, 访客", "Second Wi-Fi")
	if got := parseAndroidWIFIStatus(ambiguous); got != (adapter.WIFIState{}) {
		t.Fatalf("used an ambiguous Wi-Fi record: %+v", got)
	}
	redacted := "WifiInfo: SSID: <unknown ssid>, BSSID: 02:00:00:00:00:00, MAC: <none>"
	if got := parseAndroidWIFIStatus(redacted); got != (adapter.WIFIState{}) {
		t.Fatalf("used a redacted Wi-Fi record: %+v", got)
	}
}
