package provider

import (
	mackerel "github.com/mackerelio/mackerel-client-go"

	"github.com/SlashNephy/mackerel-operator/internal/monitor"
)

// defaultQueryEvaluateBackwardMinutes is what Mackerel applies to a query
// monitor that does not report evaluateBackwardMinutes.
const defaultQueryEvaluateBackwardMinutes = 0

// QueryMonitors returns the provider for query monitors.
func (p *MackerelProvider) QueryMonitors() MonitorProvider[monitor.QuerySettings] {
	return &typedProvider[*mackerel.MonitorQuery, monitor.QuerySettings]{
		client:     p.client,
		newMonitor: func() *mackerel.MonitorQuery { return &mackerel.MonitorQuery{Type: "query"} },
		decode: func(m *mackerel.MonitorQuery) (monitor.QuerySettings, string) {
			return monitor.QuerySettings{
				CommonSettings:          commonSettings(m.Name, m.IsMute, m.NotificationInterval),
				Operator:                m.Operator,
				Warning:                 m.Warning,
				Critical:                m.Critical,
				Query:                   m.Query,
				Legend:                  m.Legend,
				EvaluateBackwardMinutes: intOrDefault(m.EvaluateBackwardMinutes, defaultQueryEvaluateBackwardMinutes),
			}, m.Memo
		},
		encode: func(m *mackerel.MonitorQuery, s monitor.QuerySettings, memo string) error {
			var c uintConverter
			m.Name = s.Name
			m.Memo = memo
			m.IsMute = s.IsMute
			m.NotificationInterval = c.optional(s.NotificationInterval)
			m.Query = s.Query
			m.Legend = s.Legend
			m.Operator = s.Operator
			m.Warning = s.Warning
			m.Critical = s.Critical
			m.EvaluateBackwardMinutes = new(c.value(s.EvaluateBackwardMinutes))
			return c.err
		},
	}
}

func commonSettings(name string, isMute bool, notificationInterval uint64) monitor.CommonSettings {
	return monitor.CommonSettings{
		Name:                 name,
		IsMute:               isMute,
		NotificationInterval: intPtrFromUint64(notificationInterval),
	}
}
