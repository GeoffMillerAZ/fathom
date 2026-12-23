package iacfacts

// kubeScalingRule discloses the bounds that override or limit a workload's
// replica count: the autoscaler's min and max and the budget's min and max
// unavailable. Beta versions and every other field of these kinds stay withheld.
func kubeScalingRule(resourceType, path string) kubeValueRule {
	switch resourceType {
	case "autoscaling/v1/HorizontalPodAutoscaler", "autoscaling/v2/HorizontalPodAutoscaler":
		switch path {
		case "spec.minReplicas":
			return kubernetesValues[kubeValueKey{"autoscaler", "minReplicas"}]
		case "spec.maxReplicas":
			return kubernetesValues[kubeValueKey{"autoscaler", "maxReplicas"}]
		}
	case "policy/v1/PodDisruptionBudget":
		switch path {
		case "spec.minAvailable":
			return kubernetesValues[kubeValueKey{"disruption", "minAvailable"}]
		case "spec.maxUnavailable":
			return kubernetesValues[kubeValueKey{"disruption", "maxUnavailable"}]
		}
	}
	return kubeValueRule{}
}
