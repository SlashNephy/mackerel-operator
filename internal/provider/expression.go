package provider

import (
	mackerel "github.com/mackerelio/mackerel-client-go"

	"github.com/SlashNephy/mackerel-operator/internal/monitor"
)

// defaultExpressionEvaluateBackwardMinutes is what Mackerel applies to an
// expression monitor that does not report evaluateBackwardMinutes.
const defaultExpressionEvaluateBackwardMinutes = 2

// ExpressionMonitors returns the provider for expression monitors.
func (p *MackerelProvider) ExpressionMonitors() MonitorProvider[monitor.ExpressionSettings] {
	return &typedProvider[*mackerel.MonitorExpression, monitor.ExpressionSettings]{
		client:     p.client,
		newMonitor: func() *mackerel.MonitorExpression { return &mackerel.MonitorExpression{Type: "expression"} },
		decode: func(m *mackerel.MonitorExpression) (monitor.ExpressionSettings, string) {
			return monitor.ExpressionSettings{
				CommonSettings:          commonSettings(m.Name, m.IsMute, m.NotificationInterval),
				Operator:                m.Operator,
				Warning:                 m.Warning,
				Critical:                m.Critical,
				Expression:              m.Expression,
				EvaluateBackwardMinutes: intOrDefault(m.EvaluateBackwardMinutes, defaultExpressionEvaluateBackwardMinutes),
			}, m.Memo
		},
		encode: func(m *mackerel.MonitorExpression, s monitor.ExpressionSettings, memo string) error {
			var c uintConverter
			m.Name = s.Name
			m.Memo = memo
			m.IsMute = s.IsMute
			m.NotificationInterval = c.optional(s.NotificationInterval)
			m.Operator = s.Operator
			m.Warning = s.Warning
			m.Critical = s.Critical
			m.Expression = s.Expression
			m.EvaluateBackwardMinutes = new(c.value(s.EvaluateBackwardMinutes))
			return c.err
		},
	}
}
