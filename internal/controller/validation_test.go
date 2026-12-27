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
	create := func(kind, spec string) error {
		object := &unstructured.Unstructured{}
		Expect(yaml.Unmarshal([]byte(spec), &object.Object)).To(Succeed())
		object.Object = map[string]any{"spec": object.Object}
		object.SetAPIVersion("mackerel.starry.blue/v1alpha1")
		object.SetKind(kind)
		object.SetNamespace("default")
		object.SetName("validation")
		return k8sClient.Create(ctx, object, client.DryRunAll)
	}

	DescribeTable("accepts", func(kind, spec string) {
		Expect(create(kind, spec)).To(Succeed())
	},
		Entry("integer threshold", "QueryMonitor", `{query: up, operator: "<", critical: 1}`),
		Entry("quoted decimal threshold", "QueryMonitor", `{query: up, operator: ">", warning: "-90.5"}`),
		Entry("threshold with a suffix", "QueryMonitor", `{query: up, operator: ">", warning: 200G, critical: 1Ti}`),
		Entry("threshold with an exponent", "QueryMonitor", `{query: up, operator: ">", warning: "1e-3"}`),
	)

	DescribeTable("rejects", func(kind, spec, message string) {
		Expect(create(kind, spec)).To(MatchError(ContainSubstring(message)))
	},
		Entry("no threshold", "QueryMonitor", `{query: up, operator: "<"}`, "at least one of warning and critical must be set"),
		Entry("threshold that cannot be parsed", "QueryMonitor", `{query: up, operator: "<", critical: "1e1.5"}`, "must be a number"),
		Entry("unknown operator", "QueryMonitor", `{query: up, operator: ">=", critical: 1}`, "spec.operator"),
		Entry("evaluation delay out of range", "QueryMonitor",
			`{query: up, operator: "<", critical: 1, evaluateBackwardMinutes: 11}`, "spec.evaluateBackwardMinutes"),
	)
})
