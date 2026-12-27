package controller

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"
)

// The resources are written as YAML, because the Go types cannot express some of
// the values that users write.
var _ = Describe("Monitor validation", func() {
	newObject := func(kind, spec string) *unstructured.Unstructured {
		object := &unstructured.Unstructured{}
		Expect(yaml.Unmarshal([]byte(spec), &object.Object)).To(Succeed())
		object.Object = map[string]any{"spec": object.Object}
		object.SetAPIVersion("mackerel.starry.blue/v1alpha1")
		object.SetKind(kind)
		object.SetNamespace("default")
		object.SetName("validation")
		return object
	}
	create := func(kind, spec string) error {
		return k8sClient.Create(ctx, newObject(kind, spec), client.DryRunAll)
	}

	DescribeTable("accepts", func(kind, spec string) {
		Expect(create(kind, spec)).To(Succeed())
	},
		Entry("integer threshold", "QueryMonitor", `{query: up, operator: "<", critical: 1}`),
		Entry("quoted decimal threshold", "QueryMonitor", `{query: up, operator: ">", warning: "-90.5"}`),
		Entry("threshold with a suffix", "QueryMonitor", `{query: up, operator: ">", warning: 200G, critical: 1Ti}`),
		Entry("threshold with an exponent", "QueryMonitor", `{query: up, operator: ">", warning: "1e-3"}`),
		Entry("expression", "ExpressionMonitor", `{expression: "max(host(a, b))", operator: ">", critical: 1}`),
		Entry("missing duration without a threshold", "ServiceMetricMonitor",
			`{service: app, metric: m, operator: ">", duration: 1, missingDurationWarning: 10}`),
		Entry("host metric with scopes", "HostMetricMonitor",
			`{metric: cpu%, operator: ">", duration: 1, critical: 90, scopes: [app, app:web], excludeScopes: [app:batch]}`),
		Entry("connectivity without any field", "ConnectivityMonitor", `{}`),
		Entry("anomaly detection", "AnomalyDetectionMonitor",
			`{scopes: [app:web], criticalSensitivity: normal, trainingPeriodFrom: "2026-01-01T00:00:00+09:00"}`),
	)

	DescribeTable("rejects", func(kind, spec, message string) {
		Expect(create(kind, spec)).To(MatchError(ContainSubstring(message)))
	},
		Entry("no threshold", "QueryMonitor", `{query: up, operator: "<"}`, "at least one of warning and critical must be set"),
		Entry("threshold that cannot be parsed", "QueryMonitor", `{query: up, operator: "<", critical: "1e1.5"}`, "must be a number"),
		Entry("unknown operator", "QueryMonitor", `{query: up, operator: ">=", critical: 1}`, "spec.operator"),
		Entry("evaluation delay out of range", "QueryMonitor",
			`{query: up, operator: "<", critical: 1, evaluateBackwardMinutes: 11}`, "spec.evaluateBackwardMinutes"),
		Entry("evaluation delay below the minimum", "ExpressionMonitor",
			`{expression: e, operator: ">", critical: 1, evaluateBackwardMinutes: 1}`, "spec.evaluateBackwardMinutes"),
		Entry("service metric without any condition", "ServiceMetricMonitor",
			`{service: app, metric: m, operator: ">", duration: 1}`, "at least one of warning, critical, missingDurationWarning"),
		Entry("missing duration that is not a multiple of 10", "ServiceMetricMonitor",
			`{service: app, metric: m, operator: ">", duration: 1, missingDurationWarning: 15}`, "multiple of 10"),
		Entry("host metric without a threshold", "HostMetricMonitor",
			`{metric: cpu%, operator: ">", duration: 1}`, "at least one of warning and critical must be set"),
		Entry("duplicate scopes", "ConnectivityMonitor", `{scopes: [app, app]}`, "Duplicate value"),
		Entry("second spelling of a role", "ConnectivityMonitor", `{excludeScopes: ["app: web"]}`, "spec.excludeScopes"),
		Entry("unknown alert status", "ConnectivityMonitor", `{alertStatusOnGone: OK}`, "spec.alertStatusOnGone"),
		Entry("anomaly detection without a sensitivity", "AnomalyDetectionMonitor",
			`{scopes: [app:web]}`, "at least one of warningSensitivity and criticalSensitivity must be set"),
		Entry("anomaly detection for a service", "AnomalyDetectionMonitor",
			`{scopes: [app], warningSensitivity: normal}`, "spec.scopes"),
		Entry("anomaly detection without scopes", "AnomalyDetectionMonitor",
			`{scopes: [], warningSensitivity: normal}`, "spec.scopes"),
		Entry("training period that starts at the epoch", "AnomalyDetectionMonitor",
			`{scopes: [app:web], warningSensitivity: normal, trainingPeriodFrom: "1970-01-01T00:00:00Z"}`, "must be after 1970"),
	)

	DescribeTable("refuses to change", func(kind, spec, field string) {
		object := newObject(kind, spec)
		Expect(k8sClient.Create(ctx, object)).To(Succeed())
		DeferCleanup(func() { Expect(k8sClient.Delete(ctx, object)).To(Succeed()) })

		Expect(unstructured.SetNestedField(object.Object, "changed", "spec", field)).To(Succeed())
		Expect(k8sClient.Update(ctx, object, client.DryRunAll)).To(MatchError(ContainSubstring(field + " cannot be changed")))
	},
		Entry("query", "QueryMonitor", `{query: up, operator: "<", critical: 1}`, "query"),
		Entry("metric of a service", "ServiceMetricMonitor",
			`{service: app, metric: m, operator: ">", duration: 1, critical: 1}`, "metric"),
		Entry("metric of a host", "HostMetricMonitor", `{metric: m, operator: ">", duration: 1, critical: 1}`, "metric"),
	)
})
