package main

import (
	"io"
	"strings"
	"testing"

	"github.com/jedib0t/go-pretty/v6/progress"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	clienttesting "k8s.io/client-go/testing"
	metricsapi "k8s.io/metrics/pkg/apis/metrics/v1beta1"
	metricsfake "k8s.io/metrics/pkg/client/clientset/versioned/fake"

	"k8s.io/cli-runtime/pkg/genericclioptions"
)

func TestConflictingNamespaceFlags(t *testing.T) {
	cmd := newCmd(genericclioptions.IOStreams{In: strings.NewReader(""), Out: io.Discard, ErrOut: io.Discard})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"--all-namespaces", "--namespace", "default"})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "none of the others can be") {
		t.Fatalf("expected mutually exclusive flags error, got %v", err)
	}
}

func TestCollectPodResourcesAndMetrics(t *testing.T) {
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "app", Namespace: "demo"}, Status: corev1.PodStatus{Phase: corev1.PodRunning}, Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "web", Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("1.5Gi"), corev1.ResourceCPU: resource.MustParse("250m")}}}}}}
	metric := &metricsapi.PodMetrics{ObjectMeta: metav1.ObjectMeta{Name: "app", Namespace: "demo"}, Containers: []metricsapi.ContainerMetrics{{Name: "web", Usage: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("125m"), corev1.ResourceMemory: resource.MustParse("512Mi")}}}}
	opts := &Options{namespace: "demo", duration: 1, clientset: fake.NewSimpleClientset(pod), metricsclientset: metricsfake.NewSimpleClientset(metric)}
	opts.metricsclientset.(*metricsfake.Clientset).PrependReactor("list", "pods", func(action clienttesting.Action) (bool, runtime.Object, error) {
		return true, &metricsapi.PodMetricsList{Items: []metricsapi.PodMetrics{*metric}}, nil
	})
	specs := PodContainers{}
	pw := progress.NewWriter()
	if err := pods(opts, pw, specs); err != nil {
		t.Fatal(err)
	}
	if err := metrics(opts, pw, specs); err != nil {
		t.Fatal(err)
	}
	got := specs["demo__app__web"]
	if got.Requests.CPU != 250 || got.Requests.Memory != 1610612736 || got.Usage.CPU != 125 || got.Usage.Memory != 536870912 {
		t.Fatalf("unexpected resources: %+v", got)
	}
}
