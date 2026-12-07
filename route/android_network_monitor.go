package route

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/settings"
	"github.com/sagernet/sing/common"
)

type androidNetworkMonitor struct {
	enabled atomic.Bool
	refresh chan struct{}
	state   common.TypedValue[settings.AndroidNetworkState]
}

func (m *androidNetworkMonitor) enableForRuleSet(ruleSet adapter.RuleSet) {
	metadata := ruleSet.Metadata()
	if (metadata.ContainsWIFIRule || metadata.ContainsNetworkTypeRule) && !m.enabled.Swap(true) {
		m.requestRefresh()
	}
}

func (m *androidNetworkMonitor) requestRefresh() {
	if !m.enabled.Load() {
		return
	}
	select {
	case m.refresh <- struct{}{}:
	default:
	}
}

func (r *NetworkManager) startAndroidNetworkMonitor(scope *adapter.Scope) {
	ctx := scope.Context()
	monitor := r.androidNetwork
	var reportedError bool
	update := func() {
		queryCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		var interfaceName string
		if !r.autoDetectInterface {
			interfaceName = r.defaultOptions.BindInterface
		}
		state, err := settings.ReadAndroidNetworkState(queryCtx, interfaceName)
		if ctx.Err() != nil {
			return
		}
		if err != nil && !reportedError {
			r.logger.Warn("read Android network state: ", err)
		}
		reportedError = err != nil
		previous := monitor.state.Swap(state)
		if previous == state {
			return
		}
		r.onWIFIStateChanged(state.WIFI)
		if previous.InterfaceName != state.InterfaceName || previous.Type != state.Type {
			if state.InterfaceName != "" {
				r.logger.Info("updated Android network: ", state.InterfaceName, ", type ", state.Type)
			}
			r.postUpdateNetworkEnvironment()
		}
	}
	if monitor.enabled.Load() {
		select {
		case <-monitor.refresh:
		default:
		}
		update()
	}
	done := make(chan struct{})
	scope.Add(func() error {
		<-done
		return nil
	})
	go func() {
		defer close(done)
		if !monitor.enabled.Load() {
			select {
			case <-ctx.Done():
				return
			case <-monitor.refresh:
				update()
			}
		}
		// Android can change Wi-Fi or the default network without a new interface.
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-monitor.refresh:
			case <-ticker.C:
			}
			update()
		}
	}()
}
