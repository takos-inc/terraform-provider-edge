package edgev1

import (
	"errors"
	"strings"
)

const (
	containerServiceDefaultIngress        = "private"
	containerServiceDefaultMinInstances   = 0
	containerServiceDefaultMaxInstances   = 2
	containerServiceDefaultConcurrency    = 8
	containerServiceDefaultTimeoutSeconds = 300
)

// normalizeContainerServiceSpec returns the canonical JSON-shaped ContainerService/1.0.0 spec.
func normalizeContainerServiceSpec(spec map[string]any) (map[string]any, error) {
	if err := only(spec, "image", "port", "healthPath", "environment", "requiredSensitiveVars", "ingress", "outboundInternet", "scale"); err != nil {
		return nil, err
	}

	image, err := stringValue(spec["image"], 1, 512, "image")
	if err != nil || !validContainerImage(image) {
		return nil, errors.New("image must be a digest-pinned OCI reference with an explicit registry")
	}
	port, err := integer(spec["port"], 1, 65535, "port")
	if err != nil {
		return nil, err
	}
	healthPath, err := stringValue(spec["healthPath"], 1, 2048, "healthPath")
	if err != nil || !validContainerHealthPath(healthPath) {
		return nil, errors.New("healthPath must be a valid absolute probe path")
	}

	environment := map[string]any{}
	if raw, present := spec["environment"]; present {
		parsed := objectValue(raw)
		if parsed == nil || len(parsed) > 64 {
			return nil, errors.New("environment must be an object of at most 64 strings")
		}
		for key, value := range parsed {
			environment[key] = value
		}
	}
	for name, raw := range environment {
		value, err := stringValue(raw, 0, 4096, "environment."+name)
		if err != nil || !containerEnvName.MatchString(name) || reservedContainerServiceName(name) || strings.ContainsRune(value, 0) {
			return nil, errors.New("invalid ContainerService environment entry")
		}
	}

	names, err := sensitiveNames(spec)
	if err != nil {
		return nil, err
	}
	for _, rawName := range names {
		name := rawName.(string)
		if reservedContainerServiceName(name) {
			return nil, errors.New("invalid ContainerService private-input name")
		}
		if _, public := environment[name]; public {
			return nil, errors.New("public environment and private input names must be distinct")
		}
	}

	ingress := containerServiceDefaultIngress
	if raw, present := spec["ingress"]; present {
		val, ok := raw.(string)
		if !ok || (val != "public" && val != "private") {
			return nil, errors.New("ingress must be \"public\" or \"private\"")
		}
		ingress = val
	}

	outbound := false
	if raw, present := spec["outboundInternet"]; present {
		var ok bool
		if outbound, ok = raw.(bool); !ok {
			return nil, errors.New("outboundInternet must be a boolean")
		}
	}

	scale, err := normalizeContainerServiceScale(spec)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"image":                 image,
		"port":                  port,
		"healthPath":            healthPath,
		"environment":           environment,
		"requiredSensitiveVars": names,
		"ingress":               ingress,
		"outboundInternet":      outbound,
		"scale":                 scale,
	}, nil
}

func normalizeContainerServiceScale(spec map[string]any) (map[string]any, error) {
	minInstances := containerServiceDefaultMinInstances
	maxInstances := containerServiceDefaultMaxInstances
	concurrency := containerServiceDefaultConcurrency
	requestTimeoutSeconds := containerServiceDefaultTimeoutSeconds

	if raw, present := spec["scale"]; present {
		obj, err := closedObject(raw, "scale", "minInstances", "maxInstances", "concurrency", "requestTimeoutSeconds")
		if err != nil {
			return nil, err
		}
		if val, ok := obj["minInstances"]; ok {
			minInstances, err = integer(val, 0, 100, "scale.minInstances")
			if err != nil {
				return nil, err
			}
		}
		if val, ok := obj["maxInstances"]; ok {
			maxInstances, err = integer(val, 1, 1000, "scale.maxInstances")
			if err != nil {
				return nil, err
			}
		}
		if val, ok := obj["concurrency"]; ok {
			concurrency, err = integer(val, 1, 1000, "scale.concurrency")
			if err != nil {
				return nil, err
			}
		}
		if val, ok := obj["requestTimeoutSeconds"]; ok {
			requestTimeoutSeconds, err = integer(val, 1, 3600, "scale.requestTimeoutSeconds")
			if err != nil {
				return nil, err
			}
		}
	}

	if maxInstances < minInstances {
		return nil, errors.New("scale.maxInstances must be greater than or equal to scale.minInstances")
	}

	return map[string]any{
		"minInstances":          minInstances,
		"maxInstances":          maxInstances,
		"concurrency":           concurrency,
		"requestTimeoutSeconds": requestTimeoutSeconds,
	}, nil
}

func validatePartialContainerServiceSpec(spec map[string]any) error {
	if err := only(spec, "image", "port", "healthPath", "environment", "requiredSensitiveVars", "ingress", "outboundInternet", "scale"); err != nil {
		return err
	}
	if !isUnknown(spec["image"]) {
		image, err := stringValue(spec["image"], 1, 512, "image")
		if err != nil || !validContainerImage(image) {
			return errors.New("image must be a digest-pinned OCI reference with an explicit registry")
		}
	}
	if !isUnknown(spec["port"]) {
		if _, err := integer(spec["port"], 1, 65535, "port"); err != nil {
			return err
		}
	}
	if !isUnknown(spec["healthPath"]) {
		healthPath, err := stringValue(spec["healthPath"], 1, 2048, "healthPath")
		if err != nil || !validContainerHealthPath(healthPath) {
			return errors.New("healthPath must be a valid absolute probe path")
		}
	}

	envKeys := make(map[string]bool)
	if raw, present := spec["environment"]; present && !isUnknown(raw) {
		parsed := objectValue(raw)
		if parsed == nil || len(parsed) > 64 {
			return errors.New("environment must be an object of at most 64 strings")
		}
		for name, val := range parsed {
			if !containerEnvName.MatchString(name) || reservedContainerServiceName(name) {
				return errors.New("invalid ContainerService environment entry")
			}
			envKeys[name] = true
			if isUnknown(val) {
				continue
			}
			s, err := stringValue(val, 0, 4096, "environment."+name)
			if err != nil || strings.ContainsRune(s, 0) {
				return errors.New("invalid ContainerService environment entry")
			}
		}
	}

	if raw, present := spec["requiredSensitiveVars"]; present && !isUnknown(raw) {
		names, _, err := validatePartialNames(raw, 0, 64, "requiredSensitiveVars", secretNameRE.MatchString)
		if err != nil {
			return err
		}
		for _, name := range names {
			if reservedContainerServiceName(name) {
				return errors.New("invalid ContainerService private-input name")
			}
			if envKeys[name] {
				return errors.New("public environment and private input names must be distinct")
			}
		}
	}

	if raw, present := spec["ingress"]; present && !isUnknown(raw) {
		val, ok := raw.(string)
		if !ok || (val != "public" && val != "private") {
			return errors.New("ingress must be \"public\" or \"private\"")
		}
	}

	if raw, present := spec["outboundInternet"]; present && !isUnknown(raw) {
		if _, ok := raw.(bool); !ok {
			return errors.New("outboundInternet must be a boolean")
		}
	}

	if raw, present := spec["scale"]; present && !isUnknown(raw) {
		obj, err := closedObject(raw, "scale", "minInstances", "maxInstances", "concurrency", "requestTimeoutSeconds")
		if err != nil {
			return err
		}
		minVal := containerServiceDefaultMinInstances
		minKnown := true
		if val, ok := obj["minInstances"]; ok {
			if isUnknown(val) {
				minKnown = false
			} else {
				minVal, err = integer(val, 0, 100, "scale.minInstances")
				if err != nil {
					return err
				}
			}
		}
		maxVal := containerServiceDefaultMaxInstances
		maxKnown := true
		if val, ok := obj["maxInstances"]; ok {
			if isUnknown(val) {
				maxKnown = false
			} else {
				maxVal, err = integer(val, 1, 1000, "scale.maxInstances")
				if err != nil {
					return err
				}
			}
		}
		if minKnown && maxKnown && maxVal < minVal {
			return errors.New("scale.maxInstances must be greater than or equal to scale.minInstances")
		}
		if val, ok := obj["concurrency"]; ok && !isUnknown(val) {
			if _, err := integer(val, 1, 1000, "scale.concurrency"); err != nil {
				return err
			}
		}
		if val, ok := obj["requestTimeoutSeconds"]; ok && !isUnknown(val) {
			if _, err := integer(val, 1, 3600, "scale.requestTimeoutSeconds"); err != nil {
				return err
			}
		}
	}

	return nil
}

func reservedContainerServiceName(name string) bool {
	return name == "PORT" || reservedContainerName(name)
}
