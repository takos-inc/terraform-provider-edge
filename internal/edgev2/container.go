package edgev2

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	containerDefaultDiskMB               = 1024
	containerDefaultHealthTimeoutSeconds = 5
	containerDefaultStartupTimeoutSecs   = 60
	containerDefaultMinInstances         = 0
	containerDefaultMaxInstances         = 1
	containerDefaultShutdownGraceSeconds = 30
	containerMaxEnvEntries               = 128
	containerMaxEnvValueBytes            = 5120
	containerMaxEgressAllowlist          = 64
)

var (
	containerImagePattern   = regexp.MustCompile(`^([a-z0-9.-]+)(?::([1-9][0-9]{0,4}))?/([a-z0-9._/-]+)(?::([A-Za-z0-9_][A-Za-z0-9_.-]{0,127}))?@sha256:([a-f0-9]{64})$`)
	containerRepositoryPart = regexp.MustCompile(`^[a-z0-9]+(?:[._-][a-z0-9]+)*$`)
	containerEnvName        = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
	containerHealthPart     = regexp.MustCompile(`^(?:[A-Za-z0-9._~!$&'()*+,;=:@-]|%[a-fA-F0-9]{2})+$`)
	allowedContainerCPUs    = [...]float64{0.25, 0.5, 1, 2, 4}
)

func validContainerCPU(raw any) (float64, bool) {
	n, ok := number(raw)
	if !ok {
		return 0, false
	}
	for _, allowed := range allowedContainerCPUs {
		if n == allowed {
			return allowed, true
		}
	}
	return 0, false
}

func validContainerImage(image string) bool {
	if len(image) == 0 || len(image) > 512 {
		return false
	}
	match := containerImagePattern.FindStringSubmatch(image)
	if match == nil {
		return false
	}
	registry, port, repository := match[1], match[2], match[3]
	if strings.HasSuffix(registry, ".") || !validFetchHost(registry) {
		return false
	}
	if port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return false
		}
	}
	for _, part := range strings.Split(repository, "/") {
		if !containerRepositoryPart.MatchString(part) {
			return false
		}
	}
	return true
}

func validContainerHealthPath(path string) bool {
	if path == "/" {
		return true
	}
	if len(path) < 2 || len(path) > 2048 || !strings.HasPrefix(path, "/") {
		return false
	}
	for _, part := range strings.Split(path[1:], "/") {
		if !containerHealthPart.MatchString(part) {
			return false
		}
		decoded, err := url.PathUnescape(part)
		if err != nil || !utf8.ValidString(decoded) || decoded == "." || decoded == ".." || strings.ContainsAny(decoded, "/\\") || containsControl(decoded) {
			return false
		}
	}
	return true
}

func containsControl(value string) bool {
	for _, r := range value {
		if r < 32 || r == 127 {
			return true
		}
	}
	return false
}

var containerSpecFields = []string{
	"image", "exposure", "port", "cpu", "memoryMb", "diskMb",
	"healthCheck", "scaling", "shutdownGraceSeconds", "ephemeralInstance",
	"egress", "egressAllowlist", "env", "requiredSecrets", "registryAuthSecret",
}

func normalizeContainerSpec(spec map[string]any) (map[string]any, error) {
	if err := only(spec, containerSpecFields...); err != nil {
		return nil, err
	}

	image, err := stringValue(spec["image"], 1, 512, "image")
	if err != nil || !validContainerImage(image) {
		return nil, errors.New("image must be a digest-pinned OCI reference with an explicit public registry")
	}

	exposure, ok := spec["exposure"].(string)
	if !ok || (exposure != "private" && exposure != "public") {
		return nil, errors.New("exposure must be \"private\" or \"public\"")
	}

	port, err := integer(spec["port"], 1, 65535, "port")
	if err != nil {
		return nil, err
	}

	cpu, ok := validContainerCPU(spec["cpu"])
	if !ok {
		return nil, errors.New("cpu must be one of 0.25, 0.5, 1, 2, or 4")
	}

	memoryMb, err := integer(spec["memoryMb"], 128, 16384, "memoryMb")
	if err != nil {
		return nil, err
	}

	diskMb := containerDefaultDiskMB
	if rawDisk, present := spec["diskMb"]; present {
		diskMb, err = integer(rawDisk, 256, 20480, "diskMb")
		if err != nil {
			return nil, err
		}
	}

	hcObj, err := closedObject(spec["healthCheck"], "healthCheck", "path", "timeoutSeconds", "startupTimeoutSeconds")
	if err != nil {
		return nil, err
	}
	hcPath, err := stringValue(hcObj["path"], 1, 2048, "healthCheck.path")
	if err != nil || !validContainerHealthPath(hcPath) {
		return nil, errors.New("healthCheck.path must be a clean absolute HTTP path starting with '/'")
	}
	hcTimeout := containerDefaultHealthTimeoutSeconds
	if rawT, ok := hcObj["timeoutSeconds"]; ok {
		hcTimeout, err = integer(rawT, 1, 30, "healthCheck.timeoutSeconds")
		if err != nil {
			return nil, err
		}
	}
	hcStartup := containerDefaultStartupTimeoutSecs
	if rawS, ok := hcObj["startupTimeoutSeconds"]; ok {
		hcStartup, err = integer(rawS, 5, 300, "healthCheck.startupTimeoutSeconds")
		if err != nil {
			return nil, err
		}
	}
	healthCheck := map[string]any{
		"path":                  hcPath,
		"timeoutSeconds":        hcTimeout,
		"startupTimeoutSeconds": hcStartup,
	}

	minInstances := containerDefaultMinInstances
	maxInstances := containerDefaultMaxInstances
	if rawScaling, present := spec["scaling"]; present {
		sObj, err := closedObject(rawScaling, "scaling", "minInstances", "maxInstances")
		if err != nil {
			return nil, err
		}
		if rawMin, ok := sObj["minInstances"]; ok {
			minInstances, err = integer(rawMin, 0, 10, "scaling.minInstances")
			if err != nil {
				return nil, err
			}
		}
		if rawMax, ok := sObj["maxInstances"]; ok {
			maxInstances, err = integer(rawMax, 1, 100, "scaling.maxInstances")
			if err != nil {
				return nil, err
			}
		}
	}
	if maxInstances < minInstances {
		return nil, errors.New("scaling.maxInstances must be greater than or equal to scaling.minInstances")
	}
	scaling := map[string]any{
		"minInstances": minInstances,
		"maxInstances": maxInstances,
	}

	shutdownGrace := containerDefaultShutdownGraceSeconds
	if rawGrace, present := spec["shutdownGraceSeconds"]; present {
		shutdownGrace, err = integer(rawGrace, 5, 900, "shutdownGraceSeconds")
		if err != nil {
			return nil, err
		}
	}

	ephemeralInstance := false
	if rawEph, present := spec["ephemeralInstance"]; present {
		b, ok := rawEph.(bool)
		if !ok {
			return nil, errors.New("ephemeralInstance must be a boolean")
		}
		ephemeralInstance = b
	}
	if ephemeralInstance && minInstances != 0 {
		return nil, errors.New("scaling.minInstances must be 0 when ephemeralInstance is true")
	}

	egress, ok := spec["egress"].(string)
	if !ok || (egress != "none" && egress != "internet" && egress != "allowlist") {
		return nil, errors.New("egress must be \"none\", \"internet\", or \"allowlist\"")
	}

	var normAllowlist []any
	rawAllowlist, hasAllowlist := spec["egressAllowlist"]
	if egress == "allowlist" {
		if !hasAllowlist {
			return nil, errors.New("egressAllowlist is required when egress is \"allowlist\"")
		}
		items, err := array(rawAllowlist, 1, containerMaxEgressAllowlist, "egressAllowlist")
		if err != nil {
			return nil, err
		}
		seen := make(map[string]bool, len(items))
		entries := make([]string, 0, len(items))
		for i, item := range items {
			rawStr, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("egressAllowlist[%d] must be a string", i)
			}
			canon, ok := canonicalEgressAllowlistEntry(rawStr)
			if !ok {
				return nil, fmt.Errorf("egressAllowlist[%d] %q must be a public DNS hostname or public unicast IP/CIDR", i, rawStr)
			}
			if seen[canon] {
				return nil, fmt.Errorf("egressAllowlist contains duplicate entry %q", canon)
			}
			seen[canon] = true
			entries = append(entries, canon)
		}
		slices.Sort(entries)
		normAllowlist = make([]any, len(entries))
		for i, entry := range entries {
			normAllowlist[i] = entry
		}
	} else if hasAllowlist {
		return nil, errors.New("egressAllowlist must be omitted unless egress is \"allowlist\"")
	}

	usedNames := make(map[string]bool)
	env := map[string]any{}
	if rawEnv, present := spec["env"]; present {
		parsed := objectValue(rawEnv)
		if parsed == nil || len(parsed) > containerMaxEnvEntries {
			return nil, fmt.Errorf("env must be a string map of at most %d entries", containerMaxEnvEntries)
		}
		for name, rawVal := range parsed {
			if !containerEnvName.MatchString(name) {
				return nil, fmt.Errorf("invalid Container env name %q", name)
			}
			val, ok := rawVal.(string)
			if !ok || !utf8.ValidString(val) || len(val) > containerMaxEnvValueBytes || strings.ContainsRune(val, 0) {
				return nil, fmt.Errorf("invalid Container env value for %q", name)
			}
			usedNames[name] = true
			env[name] = val
		}
	}

	reqSecretsRaw, err := optionalArray(spec, 64, "requiredSecrets")
	if err != nil {
		return nil, err
	}
	reqSecrets, err := sortedNames(reqSecretsRaw, "requiredSecrets", validSecretName)
	if err != nil {
		return nil, err
	}
	for _, rawName := range reqSecrets {
		name := rawName.(string)
		if usedNames[name] {
			return nil, fmt.Errorf("secret name %q collides with env", name)
		}
		usedNames[name] = true
	}

	result := map[string]any{
		"image":                image,
		"exposure":             exposure,
		"port":                 port,
		"cpu":                  cpu,
		"memoryMb":             memoryMb,
		"diskMb":               diskMb,
		"healthCheck":          healthCheck,
		"scaling":              scaling,
		"shutdownGraceSeconds": shutdownGrace,
		"ephemeralInstance":    ephemeralInstance,
		"egress":               egress,
		"env":                  env,
		"requiredSecrets":      reqSecrets,
	}
	if egress == "allowlist" {
		result["egressAllowlist"] = normAllowlist
	}
	if rawReg, present := spec["registryAuthSecret"]; present {
		regName, ok := rawReg.(string)
		if !ok || !validSecretName(regName) {
			return nil, errors.New("registryAuthSecret must be an uppercase ASCII secret name without reserved prefixes")
		}
		if usedNames[regName] {
			return nil, fmt.Errorf("registryAuthSecret %q collides with env or requiredSecrets", regName)
		}
		result["registryAuthSecret"] = regName
	}

	return result, nil
}

func validatePartialContainerSpec(spec map[string]any) error {
	if err := only(spec, containerSpecFields...); err != nil {
		return err
	}
	if !isUnknown(spec["image"]) {
		image, err := stringValue(spec["image"], 1, 512, "image")
		if err != nil || !validContainerImage(image) {
			return errors.New("image must be a digest-pinned OCI reference with an explicit public registry")
		}
	}
	if !isUnknown(spec["exposure"]) {
		exp, ok := spec["exposure"].(string)
		if !ok || (exp != "private" && exp != "public") {
			return errors.New("exposure must be \"private\" or \"public\"")
		}
	}
	if !isUnknown(spec["port"]) {
		if _, err := integer(spec["port"], 1, 65535, "port"); err != nil {
			return err
		}
	}
	if !isUnknown(spec["cpu"]) {
		if _, ok := validContainerCPU(spec["cpu"]); !ok {
			return errors.New("cpu must be one of 0.25, 0.5, 1, 2, or 4")
		}
	}
	if !isUnknown(spec["memoryMb"]) {
		if _, err := integer(spec["memoryMb"], 128, 16384, "memoryMb"); err != nil {
			return err
		}
	}
	if rawDisk, present := spec["diskMb"]; present && !isUnknown(rawDisk) {
		if _, err := integer(rawDisk, 256, 20480, "diskMb"); err != nil {
			return err
		}
	}
	if !isUnknown(spec["healthCheck"]) {
		hcObj, err := closedObject(spec["healthCheck"], "healthCheck", "path", "timeoutSeconds", "startupTimeoutSeconds")
		if err != nil {
			return err
		}
		if !isUnknown(hcObj["path"]) {
			hcPath, err := stringValue(hcObj["path"], 1, 2048, "healthCheck.path")
			if err != nil || !validContainerHealthPath(hcPath) {
				return errors.New("healthCheck.path must be a clean absolute HTTP path starting with '/'")
			}
		}
		if rawT, ok := hcObj["timeoutSeconds"]; ok && !isUnknown(rawT) {
			if _, err := integer(rawT, 1, 30, "healthCheck.timeoutSeconds"); err != nil {
				return err
			}
		}
		if rawS, ok := hcObj["startupTimeoutSeconds"]; ok && !isUnknown(rawS) {
			if _, err := integer(rawS, 5, 300, "healthCheck.startupTimeoutSeconds"); err != nil {
				return err
			}
		}
	}
	minVal, minKnown := containerDefaultMinInstances, true
	if rawScaling, present := spec["scaling"]; present {
		if isUnknown(rawScaling) {
			minKnown = false
		} else {
			sObj, err := closedObject(rawScaling, "scaling", "minInstances", "maxInstances")
			if err != nil {
				return err
			}
			if rawMin, ok := sObj["minInstances"]; ok {
				if isUnknown(rawMin) {
					minKnown = false
				} else {
					minVal, err = integer(rawMin, 0, 10, "scaling.minInstances")
					if err != nil {
						return err
					}
				}
			}
			maxVal, maxKnown := containerDefaultMaxInstances, true
			if rawMax, ok := sObj["maxInstances"]; ok {
				if isUnknown(rawMax) {
					maxKnown = false
				} else {
					maxVal, err = integer(rawMax, 1, 100, "scaling.maxInstances")
					if err != nil {
						return err
					}
				}
			}
			if minKnown && maxKnown && maxVal < minVal {
				return errors.New("scaling.maxInstances must be greater than or equal to scaling.minInstances")
			}
		}
	}
	if rawGrace, present := spec["shutdownGraceSeconds"]; present && !isUnknown(rawGrace) {
		if _, err := integer(rawGrace, 5, 900, "shutdownGraceSeconds"); err != nil {
			return err
		}
	}
	if rawEph, present := spec["ephemeralInstance"]; present && !isUnknown(rawEph) {
		eph, ok := rawEph.(bool)
		if !ok {
			return errors.New("ephemeralInstance must be a boolean")
		}
		if eph && minKnown && minVal != 0 {
			return errors.New("scaling.minInstances must be 0 when ephemeralInstance is true")
		}
	}

	egressKnown := false
	egressVal := ""
	if !isUnknown(spec["egress"]) {
		var ok bool
		egressVal, ok = spec["egress"].(string)
		if !ok || (egressVal != "none" && egressVal != "internet" && egressVal != "allowlist") {
			return errors.New("egress must be \"none\", \"internet\", or \"allowlist\"")
		}
		egressKnown = true
	}
	rawAllow, hasAllow := spec["egressAllowlist"]
	if egressKnown {
		if egressVal == "allowlist" {
			if !hasAllow {
				return errors.New("egressAllowlist is required when egress is \"allowlist\"")
			}
		} else if hasAllow && !isUnknown(rawAllow) {
			return errors.New("egressAllowlist must be omitted unless egress is \"allowlist\"")
		}
	}
	if hasAllow && !isUnknown(rawAllow) {
		items, err := array(rawAllow, 1, containerMaxEgressAllowlist, "egressAllowlist")
		if err != nil {
			return err
		}
		seen := make(map[string]bool, len(items))
		for i, item := range items {
			if isUnknown(item) {
				continue
			}
			rawStr, ok := item.(string)
			if !ok {
				return fmt.Errorf("egressAllowlist[%d] must be a string", i)
			}
			canon, ok := canonicalEgressAllowlistEntry(rawStr)
			if !ok {
				return fmt.Errorf("egressAllowlist[%d] %q must be a public DNS hostname or public unicast IP/CIDR", i, rawStr)
			}
			if seen[canon] {
				return fmt.Errorf("egressAllowlist contains duplicate entry %q", canon)
			}
			seen[canon] = true
		}
	}

	usedNames := make(map[string]bool)
	if rawEnv, present := spec["env"]; present && !isUnknown(rawEnv) {
		parsed := objectValue(rawEnv)
		if parsed == nil || len(parsed) > containerMaxEnvEntries {
			return fmt.Errorf("env must be a string map of at most %d entries", containerMaxEnvEntries)
		}
		for name, rawVal := range parsed {
			if !containerEnvName.MatchString(name) {
				return fmt.Errorf("invalid Container env name %q", name)
			}
			usedNames[name] = true
			if isUnknown(rawVal) {
				continue
			}
			val, ok := rawVal.(string)
			if !ok || !utf8.ValidString(val) || len(val) > containerMaxEnvValueBytes || strings.ContainsRune(val, 0) {
				return fmt.Errorf("invalid Container env value for %q", name)
			}
		}
	}
	if rawSecrets, present := spec["requiredSecrets"]; present && !isUnknown(rawSecrets) {
		names, _, err := validatePartialNames(rawSecrets, 0, 64, "requiredSecrets", validSecretName)
		if err != nil {
			return err
		}
		for _, name := range names {
			if usedNames[name] {
				return fmt.Errorf("secret name %q collides with env", name)
			}
			usedNames[name] = true
		}
	}
	if rawReg, present := spec["registryAuthSecret"]; present && !isUnknown(rawReg) {
		regName, ok := rawReg.(string)
		if !ok || !validSecretName(regName) {
			return errors.New("registryAuthSecret must be an uppercase ASCII secret name without reserved prefixes")
		}
		if usedNames[regName] {
			return fmt.Errorf("registryAuthSecret %q collides with env or requiredSecrets", regName)
		}
	}

	return nil
}
